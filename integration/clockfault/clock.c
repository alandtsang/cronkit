#define _GNU_SOURCE
#include <dlfcn.h>
#include <fcntl.h>
#include <stdlib.h>
#include <time.h>
#include <sys/time.h>
#include <unistd.h>

/* Test-only wall clock injection. Monotonic clocks are never adjusted.
 * Read a bounded integer offset on each call; no privileged syscalls. */
static long offset(void) {
    char buf[32] = {0};
    int fd = open("/clockfault/offset", O_RDONLY | O_CLOEXEC);
    if (fd < 0) return 0;
    ssize_t n = read(fd, buf, sizeof(buf)-1);
    close(fd);
    if (n <= 0) return 0;
    long v = strtol(buf, NULL, 10);
    return v >= -600 && v <= 600 ? v : 0;
}
int clock_gettime(clockid_t id, struct timespec *ts) {
    int (*real)(clockid_t, struct timespec *) = dlsym(RTLD_NEXT, "clock_gettime");
    int rc = real(id, ts);
    if (!rc && (id == CLOCK_REALTIME || id == CLOCK_REALTIME_COARSE)) ts->tv_sec += offset();
    return rc;
}
int gettimeofday(struct timeval *tv, void *tz) {
    int (*real)(struct timeval *, void *) = dlsym(RTLD_NEXT, "gettimeofday");
    int rc = real(tv, tz);
    if (!rc && tv) tv->tv_sec += offset();
    return rc;
}
time_t time(time_t *out) {
    time_t (*real)(time_t *) = dlsym(RTLD_NEXT, "time");
    time_t v = real(NULL);
    if (v != (time_t)-1) v += offset();
    if (out) *out = v;
    return v;
}
