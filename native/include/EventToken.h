// Minimal WinRT event token ABI, for headers that include it under this exact name.
#ifndef PREFERANS_EVENTTOKEN_H
#define PREFERANS_EVENTTOKEN_H
#include <stdint.h>
typedef struct EventRegistrationToken { int64_t value; } EventRegistrationToken;
#endif
