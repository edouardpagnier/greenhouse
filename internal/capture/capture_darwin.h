#include <stdbool.h>
#include <stdint.h>

typedef struct gh_stream gh_stream;

// Waits for the user's answer if macOS has to ask. Not on the main thread.
bool gh_mic_allowed(void);
bool gh_system_supported(void);
// Returns NULL on failure, with the Core Audio error in err.
gh_stream *gh_open(bool system, int32_t *err);
double gh_rate(gh_stream *s);
int gh_read(gh_stream *s, float *out, int max);
bool gh_changed(gh_stream *s);
void gh_close(gh_stream *s);
void *gh_awake_begin(void);
void gh_awake_end(void *token);
