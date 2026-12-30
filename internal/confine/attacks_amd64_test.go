package confine

import "syscall"

// attacks are calls that have often been used against the kernel or other programs, and some that are newer than most filters.
var attacks = map[string]uintptr{
	"add_key": syscall.SYS_ADD_KEY, "request_key": syscall.SYS_REQUEST_KEY, "keyctl": syscall.SYS_KEYCTL,
	"ptrace": syscall.SYS_PTRACE, "process_vm_readv": 310, "process_vm_writev": 311, "kcmp": 312, "pidfd_getfd": 438, "process_madvise": 440,
	"perf_event_open": syscall.SYS_PERF_EVENT_OPEN, "bpf": 321, "userfaultfd": 323,
	"io_uring_setup": 425, "io_uring_enter": 426, "io_uring_register": 427, "io_setup": syscall.SYS_IO_SETUP,
	"personality": syscall.SYS_PERSONALITY, "modify_ldt": syscall.SYS_MODIFY_LDT, "vmsplice": syscall.SYS_VMSPLICE,
	"iopl": syscall.SYS_IOPL, "ioperm": syscall.SYS_IOPERM,
	"unshare": syscall.SYS_UNSHARE, "setns": 308, "chroot": syscall.SYS_CHROOT, "pivot_root": syscall.SYS_PIVOT_ROOT,
	"mount": syscall.SYS_MOUNT, "umount2": syscall.SYS_UMOUNT2, "open_tree": 428, "move_mount": 429, "fsopen": 430,
	"fsconfig": 431, "fsmount": 432, "fspick": 433, "mount_setattr": 442, "open_tree_attr": 467, "listmount": 458, "statmount": 457,
	"name_to_handle_at": 303, "open_by_handle_at": 304, "fanotify_init": syscall.SYS_FANOTIFY_INIT, "quotactl": syscall.SYS_QUOTACTL,
	"init_module": syscall.SYS_INIT_MODULE, "finit_module": 313, "delete_module": syscall.SYS_DELETE_MODULE,
	"kexec_load": syscall.SYS_KEXEC_LOAD, "kexec_file_load": 320, "reboot": syscall.SYS_REBOOT, "syslog": syscall.SYS_SYSLOG,
	"mbind": syscall.SYS_MBIND, "move_pages": syscall.SYS_MOVE_PAGES, "migrate_pages": syscall.SYS_MIGRATE_PAGES, "msgget": syscall.SYS_MSGGET,
	"getpid of x32": 0x40000000 + syscall.SYS_GETPID,
}
