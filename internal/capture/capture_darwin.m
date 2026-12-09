#import <AVFoundation/AVFoundation.h>
#import <CoreAudio/AudioHardwareTapping.h>
#import <CoreAudio/CATapDescription.h>
#import <CoreAudio/CoreAudio.h>
#import <Foundation/Foundation.h>
#import <stdatomic.h>
#import <stdlib.h>

#include "capture_darwin.h"

// About 5 s at 96 kHz. Core Audio writes from its real-time thread, which must
// never wait nor allocate, and Go reads: one writer, one reader, no lock.
#define RING (1u << 19)

struct gh_stream {
	AudioObjectID tap, device;
	bool aggregate;
	AudioDeviceIOProcID proc;
	double rate;
	int generation;
	bool system;
	_Atomic uint64_t written, taken;
	_Atomic bool overflow;
	float ring[RING];
};

// Incremented when the user, or macOS, switches to another device.
static _Atomic int inputGeneration, outputGeneration;

static const AudioObjectPropertyAddress defaultInput = {
	kAudioHardwarePropertyDefaultInputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};
static const AudioObjectPropertyAddress defaultOutput = {
	kAudioHardwarePropertyDefaultOutputDevice, kAudioObjectPropertyScopeGlobal, kAudioObjectPropertyElementMain};

static OSStatus deviceSwitched(AudioObjectID o, UInt32 n, const AudioObjectPropertyAddress *a, void *counter) {
	atomic_fetch_add((_Atomic int *)counter, 1);
	return noErr;
}

static void watchDevices(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		AudioObjectAddPropertyListener(kAudioObjectSystemObject, &defaultInput, deviceSwitched, &inputGeneration);
		AudioObjectAddPropertyListener(kAudioObjectSystemObject, &defaultOutput, deviceSwitched, &outputGeneration);
	});
}

// Mixes the channels of the first stream down to mono.
static OSStatus receive(AudioObjectID d, const AudioTimeStamp *now, const AudioBufferList *in, const AudioTimeStamp *t,
                        AudioBufferList *out, const AudioTimeStamp *ot, void *ctx) {
	gh_stream *s = ctx;
	if (in->mNumberBuffers == 0) return noErr;
	const AudioBuffer *b = &in->mBuffers[0];
	const float *samples = b->mData;
	UInt32 channels = b->mNumberChannels;
	if (!samples || channels == 0) return noErr;
	UInt32 frames = b->mDataByteSize / (sizeof(float) * channels);
	uint64_t w = atomic_load_explicit(&s->written, memory_order_relaxed);
	if (w + frames - atomic_load_explicit(&s->taken, memory_order_acquire) > RING) {
		atomic_store(&s->overflow, true);
		return noErr;
	}
	for (UInt32 i = 0; i < frames; i++) {
		float sum = 0;
		for (UInt32 c = 0; c < channels; c++) sum += samples[i * channels + c];
		s->ring[(w + i) % RING] = sum / channels;
	}
	atomic_store_explicit(&s->written, w + frames, memory_order_release);
	return noErr;
}

static double currentRate(AudioObjectID device) {
	AudioObjectPropertyAddress a = {
		kAudioDevicePropertyStreamFormat, kAudioObjectPropertyScopeInput, kAudioObjectPropertyElementMain};
	AudioStreamBasicDescription f = {0};
	UInt32 size = sizeof f;
	if (AudioObjectGetPropertyData(device, &a, 0, NULL, &size, &f)) return 0;
	return f.mSampleRate;
}

// A private device that receives what every app plays, without muting it.
static OSStatus openSystem(gh_stream *s) API_AVAILABLE(macos(14.2)) {
	CATapDescription *d = [[CATapDescription alloc] initStereoGlobalTapButExcludeProcesses:@[]];
	d.name = @"Greenhouse";
	d.privateTap = YES;
	d.muteBehavior = CATapUnmuted;
	OSStatus e = AudioHardwareCreateProcessTap(d, &s->tap); // macOS asks here
	if (e) return e;
	NSDictionary *a = @{
		@kAudioAggregateDeviceNameKey : @"Greenhouse",
		@kAudioAggregateDeviceUIDKey : NSUUID.UUID.UUIDString,
		@kAudioAggregateDeviceIsPrivateKey : @YES,
		@kAudioAggregateDeviceTapAutoStartKey : @NO,
		@kAudioAggregateDeviceTapListKey :
			@[ @{@kAudioSubTapUIDKey : d.UUID.UUIDString, @kAudioSubTapDriftCompensationKey : @YES} ],
	};
	e = AudioHardwareCreateAggregateDevice((__bridge CFDictionaryRef)a, &s->device);
	s->aggregate = !e;
	return e;
}

static OSStatus openMicrophone(gh_stream *s) {
	UInt32 size = sizeof s->device;
	OSStatus e = AudioObjectGetPropertyData(kAudioObjectSystemObject, &defaultInput, 0, NULL, &size, &s->device);
	return !e && s->device == kAudioObjectUnknown ? kAudioHardwareBadDeviceError : e;
}

bool gh_system_supported(void) {
	if (@available(macOS 14.2, *)) return true;
	return false;
}

bool gh_mic_allowed(void) {
	@autoreleasepool {
		__block bool ok = false;
		dispatch_semaphore_t answered = dispatch_semaphore_create(0);
		[AVCaptureDevice requestAccessForMediaType:AVMediaTypeAudio
		                         completionHandler:^(BOOL granted) {
			                         ok = granted;
			                         dispatch_semaphore_signal(answered);
		                         }];
		dispatch_semaphore_wait(answered, DISPATCH_TIME_FOREVER);
		return ok;
	}
}

gh_stream *gh_open(bool system, int32_t *err) {
	@autoreleasepool {
		watchDevices();
		gh_stream *s = calloc(1, sizeof *s);
		if (!s) {
			*err = kAudioHardwareUnspecifiedError;
			return NULL;
		}
		s->system = system;
		s->generation = atomic_load(system ? &outputGeneration : &inputGeneration);
		OSStatus e = kAudioHardwareUnsupportedOperationError;
		if (!system) e = openMicrophone(s);
		else if (@available(macOS 14.2, *)) e = openSystem(s);
		if (!e && (s->rate = currentRate(s->device)) <= 0) e = kAudioHardwareBadStreamError;
		if (!e) e = AudioDeviceCreateIOProcID(s->device, receive, s, &s->proc);
		if (!e) e = AudioDeviceStart(s->device, s->proc);
		if (!e) return s;
		*err = e;
		gh_close(s);
		return NULL;
	}
}

double gh_rate(gh_stream *s) { return s->rate; }

int gh_read(gh_stream *s, float *out, int max) {
	uint64_t t = atomic_load_explicit(&s->taken, memory_order_relaxed);
	uint64_t available = atomic_load_explicit(&s->written, memory_order_acquire) - t;
	int n = available < (uint64_t)max ? (int)available : max;
	for (int i = 0; i < n; i++) out[i] = s->ring[(t + i) % RING];
	atomic_store_explicit(&s->taken, t + n, memory_order_release);
	return n;
}

bool gh_changed(gh_stream *s) {
	return atomic_load(&s->overflow) || s->generation != atomic_load(s->system ? &outputGeneration : &inputGeneration) ||
	       currentRate(s->device) != s->rate;
}

void gh_close(gh_stream *s) {
	if (s->proc) {
		AudioDeviceStop(s->device, s->proc);
		AudioDeviceDestroyIOProcID(s->device, s->proc); // waits for the last call
	}
	if (s->aggregate) AudioHardwareDestroyAggregateDevice(s->device);
	if (s->tap) {
		if (@available(macOS 14.2, *)) AudioHardwareDestroyProcessTap(s->tap);
	}
	free(s);
}

void *gh_awake_begin(void) {
	id token = [NSProcessInfo.processInfo
		beginActivityWithOptions:NSActivityUserInitiated // no idle sleep, no App Nap
		                  reason:@"Recording a meeting"];
	return (void *)CFBridgingRetain(token);
}

void gh_awake_end(void *token) { [NSProcessInfo.processInfo endActivity:CFBridgingRelease(token)]; }
