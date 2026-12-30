package confine

import "syscall"

const auditArchitecture = 0xc000003e // AUDIT_ARCH_X86_64

// allowedCalls are what programs need. To them, the kernel does not have any others, including those of its next version.
// It began as the list of Docker, without what that allows for servers, debuggers and old programs.
var allowedCalls = []uint32{
	// Files and directories.
	syscall.SYS_READ, syscall.SYS_WRITE, syscall.SYS_OPEN, syscall.SYS_CLOSE, syscall.SYS_CREAT, syscall.SYS_STAT, syscall.SYS_FSTAT,
	syscall.SYS_LSTAT, syscall.SYS_NEWFSTATAT, syscall.SYS_LSEEK, syscall.SYS_PREAD64, syscall.SYS_PWRITE64, syscall.SYS_READV,
	syscall.SYS_WRITEV, syscall.SYS_PREADV, syscall.SYS_PWRITEV, syscall.SYS_ACCESS, syscall.SYS_FACCESSAT, syscall.SYS_OPENAT,
	syscall.SYS_GETDENTS, syscall.SYS_GETDENTS64, syscall.SYS_GETCWD, syscall.SYS_CHDIR, syscall.SYS_FCHDIR, syscall.SYS_RENAME,
	syscall.SYS_RENAMEAT, syscall.SYS_MKDIR, syscall.SYS_MKDIRAT, syscall.SYS_RMDIR, syscall.SYS_LINK, syscall.SYS_LINKAT, syscall.SYS_UNLINK,
	syscall.SYS_UNLINKAT, syscall.SYS_SYMLINK, syscall.SYS_SYMLINKAT, syscall.SYS_READLINK, syscall.SYS_READLINKAT, syscall.SYS_MKNOD,
	syscall.SYS_MKNODAT, syscall.SYS_CHMOD, syscall.SYS_FCHMOD, syscall.SYS_FCHMODAT, syscall.SYS_CHOWN, syscall.SYS_FCHOWN,
	syscall.SYS_LCHOWN, syscall.SYS_FCHOWNAT, syscall.SYS_UMASK, syscall.SYS_TRUNCATE, syscall.SYS_FTRUNCATE, syscall.SYS_FALLOCATE,
	syscall.SYS_UTIME, syscall.SYS_UTIMES, syscall.SYS_FUTIMESAT, syscall.SYS_UTIMENSAT, syscall.SYS_STATFS, syscall.SYS_FSTATFS,
	syscall.SYS_SYNC, syscall.SYS_FSYNC, syscall.SYS_FDATASYNC, syscall.SYS_SYNC_FILE_RANGE, syscall.SYS_FADVISE64, syscall.SYS_READAHEAD,
	syscall.SYS_SENDFILE, syscall.SYS_SPLICE, syscall.SYS_FLOCK, syscall.SYS_FCNTL, syscall.SYS_IOCTL, syscall.SYS_DUP, syscall.SYS_DUP2,
	syscall.SYS_DUP3, syscall.SYS_INOTIFY_INIT, syscall.SYS_INOTIFY_INIT1, syscall.SYS_INOTIFY_ADD_WATCH, syscall.SYS_INOTIFY_RM_WATCH,
	306, // syncfs
	316, // renameat2
	326, // copy_file_range
	327, // preadv2
	328, // pwritev2
	332, // statx
	436, // close_range
	437, // openat2
	439, // faccessat2
	452, // fchmodat2

	// Their attributes.
	syscall.SYS_SETXATTR, syscall.SYS_LSETXATTR, syscall.SYS_FSETXATTR, syscall.SYS_GETXATTR, syscall.SYS_LGETXATTR, syscall.SYS_FGETXATTR,
	syscall.SYS_LISTXATTR, syscall.SYS_LLISTXATTR, syscall.SYS_FLISTXATTR, syscall.SYS_REMOVEXATTR, syscall.SYS_LREMOVEXATTR,
	syscall.SYS_FREMOVEXATTR,
	463, // setxattrat
	464, // getxattrat
	465, // listxattrat
	466, // removexattrat

	// Memory.
	syscall.SYS_MMAP, syscall.SYS_MPROTECT, syscall.SYS_MUNMAP, syscall.SYS_BRK, syscall.SYS_MREMAP, syscall.SYS_MSYNC, syscall.SYS_MINCORE,
	syscall.SYS_MADVISE, syscall.SYS_MLOCK, syscall.SYS_MUNLOCK, syscall.SYS_MLOCKALL, syscall.SYS_MUNLOCKALL,
	319, // memfd_create
	325, // mlock2
	329, // pkey_mprotect
	330, // pkey_alloc
	331, // pkey_free
	451, // cachestat
	453, // map_shadow_stack
	462, // mseal

	// Processes and threads. Landlock decides about new namespaces.
	syscall.SYS_CLONE, syscall.SYS_FORK, syscall.SYS_VFORK, syscall.SYS_EXECVE, syscall.SYS_EXIT, syscall.SYS_EXIT_GROUP, syscall.SYS_WAIT4,
	syscall.SYS_WAITID, syscall.SYS_GETPID, syscall.SYS_GETPPID, syscall.SYS_GETTID, syscall.SYS_GETPGRP, syscall.SYS_GETPGID,
	syscall.SYS_SETPGID, syscall.SYS_GETSID, syscall.SYS_SETSID, syscall.SYS_SET_TID_ADDRESS, syscall.SYS_SET_ROBUST_LIST,
	syscall.SYS_GET_ROBUST_LIST, syscall.SYS_FUTEX, syscall.SYS_ARCH_PRCTL, syscall.SYS_PRCTL,
	322, // execveat
	324, // membarrier
	334, // rseq
	424, // pidfd_send_signal
	434, // pidfd_open
	435, // clone3
	449, // futex_waitv
	454, // futex_wake
	455, // futex_wait
	456, // futex_requeue

	// Users and rights, of which the program can only give up more.
	syscall.SYS_GETUID, syscall.SYS_GETEUID, syscall.SYS_GETRESUID, syscall.SYS_GETGID, syscall.SYS_GETEGID, syscall.SYS_GETRESGID,
	syscall.SYS_GETGROUPS, syscall.SYS_SETUID, syscall.SYS_SETGID, syscall.SYS_SETREUID, syscall.SYS_SETREGID, syscall.SYS_SETRESUID,
	syscall.SYS_SETRESGID, syscall.SYS_SETGROUPS, syscall.SYS_CAPGET, syscall.SYS_CAPSET,
	317, // seccomp
	444, // landlock_create_ruleset
	445, // landlock_add_rule
	446, // landlock_restrict_self

	// Processor time and limits.
	syscall.SYS_SCHED_YIELD, syscall.SYS_SCHED_GETAFFINITY, syscall.SYS_SCHED_SETAFFINITY, syscall.SYS_SCHED_GETPARAM,
	syscall.SYS_SCHED_SETPARAM, syscall.SYS_SCHED_GETSCHEDULER, syscall.SYS_SCHED_SETSCHEDULER, syscall.SYS_SCHED_GET_PRIORITY_MAX,
	syscall.SYS_SCHED_GET_PRIORITY_MIN, syscall.SYS_SCHED_RR_GET_INTERVAL, syscall.SYS_GETPRIORITY, syscall.SYS_SETPRIORITY,
	syscall.SYS_IOPRIO_GET, syscall.SYS_IOPRIO_SET, syscall.SYS_GETRLIMIT, syscall.SYS_SETRLIMIT, syscall.SYS_PRLIMIT64, syscall.SYS_GETRUSAGE,
	syscall.SYS_TIMES,
	309, // getcpu
	314, // sched_setattr
	315, // sched_getattr

	// Signals.
	syscall.SYS_RT_SIGACTION, syscall.SYS_RT_SIGPROCMASK, syscall.SYS_RT_SIGRETURN, syscall.SYS_RT_SIGPENDING, syscall.SYS_RT_SIGTIMEDWAIT,
	syscall.SYS_RT_SIGQUEUEINFO, syscall.SYS_RT_TGSIGQUEUEINFO, syscall.SYS_RT_SIGSUSPEND, syscall.SYS_SIGALTSTACK, syscall.SYS_KILL,
	syscall.SYS_TKILL, syscall.SYS_TGKILL, syscall.SYS_PAUSE, syscall.SYS_RESTART_SYSCALL, syscall.SYS_SIGNALFD, syscall.SYS_SIGNALFD4,

	// Time.
	syscall.SYS_TIME, syscall.SYS_GETTIMEOFDAY, syscall.SYS_CLOCK_GETTIME, syscall.SYS_CLOCK_GETRES, syscall.SYS_CLOCK_NANOSLEEP,
	syscall.SYS_NANOSLEEP, syscall.SYS_ALARM, syscall.SYS_GETITIMER, syscall.SYS_SETITIMER, syscall.SYS_TIMER_CREATE,
	syscall.SYS_TIMER_SETTIME, syscall.SYS_TIMER_GETTIME, syscall.SYS_TIMER_GETOVERRUN, syscall.SYS_TIMER_DELETE, syscall.SYS_TIMERFD_CREATE,
	syscall.SYS_TIMERFD_SETTIME, syscall.SYS_TIMERFD_GETTIME,

	// Waiting for several things at once.
	syscall.SYS_POLL, syscall.SYS_PPOLL, syscall.SYS_SELECT, syscall.SYS_PSELECT6, syscall.SYS_EPOLL_CREATE, syscall.SYS_EPOLL_CREATE1,
	syscall.SYS_EPOLL_CTL, syscall.SYS_EPOLL_WAIT, syscall.SYS_EPOLL_PWAIT, syscall.SYS_EVENTFD, syscall.SYS_EVENTFD2,
	441, // epoll_pwait2

	// Sockets, pipes, and memory shared with other programs.
	syscall.SYS_PIPE, syscall.SYS_PIPE2, syscall.SYS_SOCKET, syscall.SYS_SOCKETPAIR, syscall.SYS_CONNECT, syscall.SYS_ACCEPT,
	syscall.SYS_ACCEPT4, syscall.SYS_BIND, syscall.SYS_LISTEN, syscall.SYS_GETSOCKNAME, syscall.SYS_GETPEERNAME, syscall.SYS_SETSOCKOPT,
	syscall.SYS_GETSOCKOPT, syscall.SYS_SENDTO, syscall.SYS_RECVFROM, syscall.SYS_SENDMSG, syscall.SYS_RECVMSG, syscall.SYS_RECVMMSG,
	syscall.SYS_SHUTDOWN, syscall.SYS_SHMGET, syscall.SYS_SHMAT, syscall.SYS_SHMCTL, syscall.SYS_SHMDT, syscall.SYS_SEMGET, syscall.SYS_SEMOP,
	syscall.SYS_SEMTIMEDOP, syscall.SYS_SEMCTL,
	307, // sendmmsg

	// What the machine is, and random numbers.
	syscall.SYS_UNAME, syscall.SYS_SYSINFO,
	318, // getrandom
}

// partCalls let a program put parts of itself into namespaces, together with a clone that Landlock allows.
var partCalls = []uint32{syscall.SYS_UNSHARE, syscall.SYS_CHROOT}
