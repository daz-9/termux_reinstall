#define _GNU_SOURCE
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <linux/input.h>
#include <poll.h>
#include <signal.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

#define MAX_KBDS 16
#define BITS_PER_LONG (sizeof(unsigned long) * 8)
#define NBITS(x) ((((x) - 1) / BITS_PER_LONG) + 1)

struct tgui_evdev_key_pkt {
    uint32_t keycode;
    uint32_t value;
};

struct kbd_dev {
    int fd;
    char path[256];
    char name[256];
};

static volatile sig_atomic_t g_running = 1;

static void on_sig(int sig) {
    (void) sig;
    g_running = 0;
}

static bool test_bit(int bit, const unsigned long *arr) {
    return (arr[bit / BITS_PER_LONG] >> (bit % BITS_PER_LONG)) & 1UL;
}

static bool is_hardware_keyboard(int fd, char *name_out, size_t name_sz) {
    unsigned long evbits[NBITS(EV_MAX)] = { 0 };
    unsigned long keybits[NBITS(KEY_MAX)] = { 0 };

    if (ioctl(fd, EVIOCGBIT(0, sizeof(evbits)), evbits) < 0) {
        return false;
    }
    if (!test_bit(EV_KEY, evbits)) {
        return false;
    }
    if (ioctl(fd, EVIOCGBIT(EV_KEY, sizeof(keybits)), keybits) < 0) {
        return false;
    }
    if (!test_bit(KEY_A, keybits) || !test_bit(KEY_Z, keybits) ||
        !test_bit(KEY_ENTER, keybits)) {
        return false;
    }
    if (name_out && name_sz > 0) {
        if (ioctl(fd, EVIOCGNAME(name_sz), name_out) < 0) {
            snprintf(name_out, name_sz, "unknown");
        }
        name_out[name_sz - 1] = '\0';
    }
    return true;
}

static bool is_already_open(const struct kbd_dev *kbds, int count, const char *path) {
    for (int i = 0; i < count; i++) {
        if (strcmp(kbds[i].path, path) == 0) {
            return true;
        }
    }
    return false;
}

static void scan_keyboards(struct kbd_dev *kbds, int *count, bool list_only) {
    DIR *dir = opendir("/dev/input");
    if (!dir) {
        return;
    }
    struct dirent *ent;
    while ((ent = readdir(dir)) != NULL) {
        if (strncmp(ent->d_name, "event", 5) != 0) {
            continue;
        }
        char path[256];
        snprintf(path, sizeof(path), "/dev/input/%s", ent->d_name);
        if (!list_only && is_already_open(kbds, *count, path)) {
            continue;
        }
        int fd = open(path, O_RDONLY | O_NONBLOCK | O_CLOEXEC);
        if (fd < 0) {
            continue;
        }
        char name[256] = { 0 };
        if (is_hardware_keyboard(fd, name, sizeof(name))) {
            if (list_only) {
                printf("%s: %s\n", path, name);
                close(fd);
            } else if (*count < MAX_KBDS) {
                kbds[*count].fd = fd;
                snprintf(kbds[*count].path, sizeof(kbds[*count].path), "%s", path);
                snprintf(kbds[*count].name, sizeof(kbds[*count].name), "%s", name);
                (*count)++;
            } else {
                close(fd);
            }
        } else {
            close(fd);
        }
    }
    closedir(dir);
}

static void close_kbd(struct kbd_dev *kbds, int *count, int idx) {
    close(kbds[idx].fd);
    if (idx < *count - 1) {
        kbds[idx] = kbds[*count - 1];
    }
    (*count)--;
}

int main(int argc, char **argv) {
    if (argc >= 2 && strcmp(argv[1], "--list") == 0) {
        struct kbd_dev dummy[MAX_KBDS];
        int dummy_count = 0;
        scan_keyboards(dummy, &dummy_count, true);
        return 0;
    }
    if (argc < 2) {
        fprintf(stderr, "Usage: %s <--list | socket_path [parent_pid]>\n", argv[0]);
        return 1;
    }

    const char *sock_path = argv[1];
    pid_t parent_pid = (argc >= 3) ? (pid_t) atoi(argv[2]) : 0;

    if (strlen(sock_path) >= sizeof(((struct sockaddr_un *) 0)->sun_path)) {
        fprintf(stderr, "Socket path too long: %s\n", sock_path);
        return 1;
    }

    signal(SIGINT, on_sig);
    signal(SIGTERM, on_sig);
    signal(SIGPIPE, SIG_IGN);

    int sfd = socket(AF_UNIX, SOCK_DGRAM | SOCK_NONBLOCK | SOCK_CLOEXEC, 0);
    if (sfd < 0) {
        perror("socket");
        return 1;
    }

    struct sockaddr_un addr;
    memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    snprintf(addr.sun_path, sizeof(addr.sun_path), "%s", sock_path);

    struct kbd_dev kbds[MAX_KBDS];
    int kbd_count = 0;
    scan_keyboards(kbds, &kbd_count, false);

    int ticks = 0;
    while (g_running) {
        if (parent_pid > 0 && kill(parent_pid, 0) != 0 && errno == ESRCH) {
            break;
        }

        if (kbd_count == 0 || ticks >= 3) {
            scan_keyboards(kbds, &kbd_count, false);
            ticks = 0;
        }

        struct pollfd pfds[MAX_KBDS];
        for (int i = 0; i < kbd_count; i++) {
            pfds[i].fd = kbds[i].fd;
            pfds[i].events = POLLIN;
            pfds[i].revents = 0;
        }

        int ret = poll(pfds, kbd_count, 1000);
        if (ret < 0) {
            if (errno == EINTR) {
                continue;
            }
            break;
        }
        if (ret == 0) {
            ticks++;
            continue;
        }

        for (int i = kbd_count - 1; i >= 0; i--) {
            if (pfds[i].revents & (POLLERR | POLLHUP | POLLNVAL)) {
                close_kbd(kbds, &kbd_count, i);
                continue;
            }
            if (!(pfds[i].revents & POLLIN)) {
                continue;
            }
            struct input_event evs[32];
            ssize_t n;
            bool dead = false;
            while ((n = read(kbds[i].fd, evs, sizeof(evs))) > 0) {
                size_t nev = (size_t) n / sizeof(evs[0]);
                for (size_t j = 0; j < nev; j++) {
                    if (evs[j].type == EV_KEY && (evs[j].value == 0 || evs[j].value == 1)) {
                        struct tgui_evdev_key_pkt pkt = {
                            .keycode = evs[j].code,
                            .value = (uint32_t) evs[j].value,
                        };
                        sendto(sfd, &pkt, sizeof(pkt), MSG_DONTWAIT,
                               (struct sockaddr *) &addr, sizeof(addr));
                    }
                }
            }
            if (n < 0 && errno != EAGAIN && errno != EWOULDBLOCK) {
                dead = true;
            } else if (n == 0) {
                dead = true;
            }
            if (dead) {
                close_kbd(kbds, &kbd_count, i);
            }
        }
    }

    for (int i = 0; i < kbd_count; i++) {
        close(kbds[i].fd);
    }
    close(sfd);
    return 0;
}
