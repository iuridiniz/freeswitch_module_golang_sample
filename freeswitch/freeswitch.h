#ifndef _FREESWITCH_GLUE_H
#define _FREESWITCH_GLUE_H

#include <switch.h>

/* cgo //export functions cannot use `const char *` directly in Go signatures,
 * so cchar_t aliases `const char` for exported Go parameters.
 * See: https://stackoverflow.com/a/32940436/1522342 */
typedef const char cchar_t;

void _log_on_channel(switch_log_level_t level, const char *file, const char *func, int line, const char *msg);
void _stream_write_function(switch_stream_handle_t *stream, const char *msg);

/* switch_core_session_locate is a macro (it splices in __FILE__/__LINE__),
 * so cgo cannot call it directly; these shims wrap locate/unlock from C. */
switch_core_session_t *_session_locate(const char *uuid);
void _session_unlock(switch_core_session_t *session);

#endif
