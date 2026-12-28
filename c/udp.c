/*
  udp: datagrams for asking/udp.bx, which BinX's own `net` doesn't have yet.

  BinX sees a socket as a number, made of a slot of the table below and a count that
  changes with each use of the slot: a number that was closed never means another
  socket. Nothing here waits for longer than BinX asks, a fraction of a millisecond:
  the waiting itself is BinX's `time.sleep`.
*/

#if defined(__APPLE__)
#define __APPLE_USE_RFC_3542 1
#else
#define _GNU_SOURCE 1
#endif

#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <net/if.h>
#include <netinet/in.h>
#include <poll.h>
#include <sched.h>
#include <stdatomic.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <time.h>
#include <unistd.h>

#include "binx.h"

#define SLOTS 16384
#define LARGEST 65535

/* What a datagram's sender is written as: sockaddr length, sockaddr, and the address of
   this computer that it came to, so that the answer leaves from the same one. */
#define ADDRESS 28
#define HEAD (1 + ADDRESS + 1 + 16 + 4)

typedef struct {
    atomic_int busy;     /* one thread at a time uses a slot */
    int fd;              /* 0: free (0 is never a socket here) */
    int count;           /* how many times the slot was used */
    int64_t ends;        /* when its owner must be done with it, in ms; 0: never */
} slot;

static slot slots[SLOTS];
static atomic_int next_slot;

static int64_t now_ms(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (int64_t)t.tv_sec * 1000 + t.tv_nsec / 1000000;
}

static void lock(slot *s) {
    while (atomic_exchange_explicit(&s->busy, 1, memory_order_acquire)) sched_yield();
}

static void unlock(slot *s) {
    atomic_store_explicit(&s->busy, 0, memory_order_release);
}

/* The slot of a number, locked, or NULL when that socket is closed. */
static slot *open_slot(int64_t number) {
    if (number < 0) return NULL;
    slot *s = &slots[number % SLOTS];
    lock(s);
    if (s->fd != 0 && s->count == number / SLOTS) return s;
    unlock(s);
    return NULL;
}

/* A number for a socket. One whose owner was stopped before it closed it ends here. */
static int64_t keep(int fd, int64_t life_ms) {
    int64_t now = now_ms();
    for (int i = 0; i < SLOTS; i++) {
        unsigned at = (unsigned)atomic_fetch_add(&next_slot, 1) % SLOTS;
        slot *s = &slots[at];
        lock(s);
        if (s->fd != 0 && s->ends != 0 && s->ends < now) {
            close(s->fd);
            s->fd = 0;
        }
        if (s->fd == 0) {
            s->fd = fd;
            s->count = (s->count + 1) & 0x3fffffff;
            s->ends = life_ms > 0 ? now + life_ms : 0;
            int64_t number = (int64_t)s->count * SLOTS + at;
            unlock(s);
            return number;
        }
        unlock(s);
    }
    close(fd);
    return -EMFILE;
}

static int ready_socket(int family) {
    int fd = socket(family, SOCK_DGRAM, 0);
    if (fd < 0) return -errno;
    int flags = fcntl(fd, F_GETFL, 0);
    if (fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0 || fcntl(fd, F_SETFD, FD_CLOEXEC) < 0) {
        int why = errno;
        close(fd);
        return -why;
    }
    return fd;
}

/* Beside the errors of the system, one of its own. */
#define NO_ADDRESS 1000000

/* A socket address of either family. */
typedef union {
    struct sockaddr any;
    struct sockaddr_in v4;
    struct sockaddr_in6 v6;
} place;

/* Fills `to` from an IP address, as text, and a port: its size, or 0 when the text isn't
   one. Written out here, since the C library's own search for names can't be a part of the
   programs of one file that BinX makes on Linux. */
static socklen_t resolve(binx_text address, int64_t port, place *to) {
    char text[INET6_ADDRSTRLEN];
    memset(to, 0, sizeof *to);
    if (port < 0 || port > 65535 || memchr(address.data, 0, address.len)) return 0;

    /* What follows a % is the network card of an address that is one link's own. */
    const char *zone = memchr(address.data, '%', address.len);
    size_t size = zone ? (size_t)(zone - address.data) : address.len;
    if (size >= sizeof text) return 0;
    memcpy(text, address.data, size);
    text[size] = 0;

    if (!zone && inet_pton(AF_INET, text, &to->v4.sin_addr) == 1) {
        to->v4.sin_family = AF_INET;
        to->v4.sin_port = htons((uint16_t)port);
        return sizeof to->v4;
    }
    if (inet_pton(AF_INET6, text, &to->v6.sin6_addr) != 1) return 0;
    to->v6.sin6_family = AF_INET6;
    to->v6.sin6_port = htons((uint16_t)port);
    if (zone) {
        char name[IF_NAMESIZE];
        size_t left = address.len - size - 1;
        if (left == 0 || left >= sizeof name) return 0;
        memcpy(name, zone + 1, left);
        name[left] = 0;
        unsigned card = if_nametoindex(name);
        if (card == 0 && strspn(name, "0123456789") == left && left < 10) card = (unsigned)atoi(name);
        if (card == 0) return 0;
        to->v6.sin6_scope_id = card;
    }
    return sizeof to->v6;
}

/* A socket that talks with one server only: the system drops what others send. */
int64_t udp_open(binx_text address, int64_t port, int64_t life_ms) {
    place to;
    socklen_t length = resolve(address, port, &to);
    if (length == 0) return -NO_ADDRESS;
    int fd = ready_socket(to.any.sa_family);
    if (fd >= 0 && connect(fd, &to.any, length) < 0) {
        int why = errno;
        close(fd);
        fd = -why;
    }
    return fd < 0 ? fd : keep(fd, life_ms);
}

/* A server's socket. */
int64_t udp_bind(binx_text address, int64_t port) {
    place at;
    socklen_t length = resolve(address, port, &at);
    if (length == 0) return -NO_ADDRESS;
    int fd = ready_socket(at.any.sa_family);
    int yes = 1, no = 0, size = 4 << 20;
    if (fd >= 0) {
        setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &size, sizeof size);
        setsockopt(fd, SOL_SOCKET, SO_SNDBUF, &size, sizeof size);
        if (at.any.sa_family == AF_INET6) {
            setsockopt(fd, IPPROTO_IPV6, IPV6_V6ONLY, &no, sizeof no);
            setsockopt(fd, IPPROTO_IPV6, IPV6_RECVPKTINFO, &yes, sizeof yes);
        } else {
#ifdef IP_RECVPKTINFO
            setsockopt(fd, IPPROTO_IP, IP_RECVPKTINFO, &yes, sizeof yes);
#else
            setsockopt(fd, IPPROTO_IP, IP_PKTINFO, &yes, sizeof yes);
#endif
        }
        if (bind(fd, &at.any, length) < 0) {
            int why = errno;
            close(fd);
            fd = -why;
        }
    }
    return fd < 0 ? fd : keep(fd, 0);
}

/* The same socket under another number, for another worker. */
int64_t udp_share(int64_t number) {
    slot *s = open_slot(number);
    if (!s) return -EBADF;
    int fd = fcntl(s->fd, F_DUPFD_CLOEXEC, 3);
    int why = errno;
    unlock(s);
    return fd < 0 ? -why : keep(fd, 0);
}

int64_t udp_port(int64_t number) {
    slot *s = open_slot(number);
    if (!s) return -EBADF;
    struct sockaddr_storage at;
    socklen_t size = sizeof at;
    int failed = getsockname(s->fd, (struct sockaddr *)&at, &size);
    unlock(s);
    if (failed) return -EBADF;
    return ntohs(at.ss_family == AF_INET6 ? ((struct sockaddr_in6 *)&at)->sin6_port
                                          : ((struct sockaddr_in *)&at)->sin_port);
}

void udp_close(int64_t number) {
    slot *s = open_slot(number);
    if (!s) return;
    close(s->fd);
    s->fd = 0;
    unlock(s);
}

/* 0, or minus the error. */
int64_t udp_send(int64_t number, binx_bytes data) {
    slot *s = open_slot(number);
    if (!s) return -EBADF;
    ssize_t n = send(s->fd, data.data, data.len, 0);
    int why = errno;
    unlock(s);
    return n < 0 ? -why : 0;
}

/* Waits at most `us` microseconds for a datagram: 1 when there is one, 0 when not. */
static int wait_for(int fd, int64_t us) {
    struct pollfd p = {.fd = fd, .events = POLLIN};
    if (us <= 0) return poll(&p, 1, 0) > 0;
#if defined(__linux__)
    struct timespec t = {.tv_sec = 0, .tv_nsec = us * 1000};
    return ppoll(&p, 1, &t, NULL) > 0;
#else
    struct timeval t = {.tv_sec = 0, .tv_usec = (int)us};
    if (fd >= FD_SETSIZE) return poll(&p, 1, 0) > 0;
    fd_set set;
    FD_ZERO(&set);
    FD_SET(fd, &set);
    return select(fd + 1, &set, NULL, NULL, &t) > 0;
#endif
}

/* A datagram of the server. Nothing when none came in `us` microseconds. An error (the
   server's computer says that nobody listens) is one empty answer. */
binx_result udp_receive(int64_t number, int64_t us) {
    static _Thread_local unsigned char data[LARGEST + 1];
    slot *s = open_slot(number);
    if (!s) return binx_give("", 0);
    ssize_t n = recv(s->fd, data, sizeof data, 0);
    if (n < 0 && (errno == EAGAIN || errno == EWOULDBLOCK) && us > 0 && wait_for(s->fd, us)) {
        n = recv(s->fd, data, sizeof data, 0);
    }
    int why = errno;
    unlock(s);
    if (n < 0) return why == EAGAIN || why == EWOULDBLOCK || why == EINTR ? binx_none() : binx_give("", 0);
    return binx_give((const char *)data, (size_t)n);
}

/* The same from anybody: HEAD bytes that say who, then the datagram. */
binx_result udp_receive_from(int64_t number, int64_t us) {
    static _Thread_local unsigned char data[HEAD + LARGEST + 1];
    slot *s = open_slot(number);
    if (!s) return binx_give("", 0);
    if (us > 0) wait_for(s->fd, us);

    union {
        struct cmsghdr align;
        unsigned char room[128];
    } control;
    struct sockaddr_storage from;
    memset(&from, 0, sizeof from);
    struct iovec part = {.iov_base = data + HEAD, .iov_len = LARGEST};
    struct msghdr m = {0};
    m.msg_name = &from;
    m.msg_namelen = sizeof from;
    m.msg_iov = &part;
    m.msg_iovlen = 1;
    m.msg_control = &control;
    m.msg_controllen = sizeof control;
    ssize_t n = recvmsg(s->fd, &m, 0);
    unlock(s);
    if (n < 0) return binx_none();

    memset(data, 0, HEAD);
    size_t size = from.ss_family == AF_INET6 ? sizeof(struct sockaddr_in6) : sizeof(struct sockaddr_in);
    data[0] = (unsigned char)size;
    memcpy(data + 1, &from, size);
    unsigned char *to = data + 1 + ADDRESS;
    for (struct cmsghdr *c = CMSG_FIRSTHDR(&m); c; c = CMSG_NXTHDR(&m, c)) {
        if (c->cmsg_level == IPPROTO_IP && c->cmsg_type == IP_PKTINFO) {
            struct in_pktinfo info;
            memcpy(&info, CMSG_DATA(c), sizeof info);
            to[0] = 4;
            memcpy(to + 1, &info.ipi_addr, 4);
        }
        if (c->cmsg_level == IPPROTO_IPV6 && c->cmsg_type == IPV6_PKTINFO) {
            struct in6_pktinfo info;
            memcpy(&info, CMSG_DATA(c), sizeof info);
            uint32_t card = info.ipi6_ifindex;
            to[0] = 6;
            memcpy(to + 1, &info.ipi6_addr, 16);
            memcpy(to + 17, &card, 4);
        }
    }
    return binx_give((const char *)data, HEAD + (size_t)n);
}

/* Sends an answer to the sender of a datagram, from the address that it was sent to. */
int64_t udp_send_to(int64_t number, binx_bytes to, binx_bytes data) {
    if (to.len < HEAD || (to.data[0] != sizeof(struct sockaddr_in) && to.data[0] != sizeof(struct sockaddr_in6))) return -EINVAL;
    slot *s = open_slot(number);
    if (!s) return -EBADF;

    struct sockaddr_storage address;
    memcpy(&address, to.data + 1, to.data[0]);
    struct iovec part = {.iov_base = (void *)data.data, .iov_len = data.len};
    union {
        struct cmsghdr align;
        unsigned char room[128];
    } control;
    memset(&control, 0, sizeof control);
    struct msghdr m = {0};
    m.msg_name = &address;
    m.msg_namelen = to.data[0];
    m.msg_iov = &part;
    m.msg_iovlen = 1;
    m.msg_control = &control;
    const unsigned char *from = (const unsigned char *)to.data + 1 + ADDRESS;
    if (from[0] == 4) {
        struct in_pktinfo info = {0};
        memcpy(&info.ipi_spec_dst, from + 1, 4);
        m.msg_controllen = CMSG_SPACE(sizeof info);
        struct cmsghdr *c = CMSG_FIRSTHDR(&m);
        c->cmsg_level = IPPROTO_IP;
        c->cmsg_type = IP_PKTINFO;
        c->cmsg_len = CMSG_LEN(sizeof info);
        memcpy(CMSG_DATA(c), &info, sizeof info);
    } else if (from[0] == 6) {
        struct in6_pktinfo info = {0};
        uint32_t card;
        memcpy(&info.ipi6_addr, from + 1, 16);
        memcpy(&card, from + 17, 4);
        /* The network card matters only for addresses that are one link's own. */
        info.ipi6_ifindex = from[1] == 0xfe && (from[2] & 0xc0) == 0x80 ? card : 0;
        m.msg_controllen = CMSG_SPACE(sizeof info);
        struct cmsghdr *c = CMSG_FIRSTHDR(&m);
        c->cmsg_level = IPPROTO_IPV6;
        c->cmsg_type = IPV6_PKTINFO;
        c->cmsg_len = CMSG_LEN(sizeof info);
        memcpy(CMSG_DATA(c), &info, sizeof info);
    } else {
        m.msg_control = NULL;
        m.msg_controllen = 0;
    }
    ssize_t n = sendmsg(s->fd, &m, 0);
    int why = errno;
    unlock(s);
    return n < 0 ? -why : 0;
}

/* Who sent it: 4 or 16 bytes of address, then the port in two. */
binx_result udp_sender(binx_bytes head) {
    unsigned char out[18];
    if (head.len < HEAD) return binx_give("", 0);
    if (head.data[0] == sizeof(struct sockaddr_in)) {
        struct sockaddr_in a;
        memcpy(&a, head.data + 1, sizeof a);
        memcpy(out, &a.sin_addr, 4);
        memcpy(out + 4, &a.sin_port, 2);
        return binx_give((const char *)out, 6);
    }
    struct sockaddr_in6 a;
    memcpy(&a, head.data + 1, sizeof a);
    memcpy(out, &a.sin6_addr, 16);
    memcpy(out + 16, &a.sin6_port, 2);
    return binx_give((const char *)out, 18);
}

/* What an error's number means. */
binx_result udp_why(int64_t error) {
    const char *text = error == NO_ADDRESS ? "it isn't an IP address and a port" : strerror((int)error);
    return binx_give(text, strlen(text));
}
