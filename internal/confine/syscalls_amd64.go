package confine

import "syscall"

const auditArchitecture = 0xc000003e // AUDIT_ARCH_X86_64

// foreignCalls is the first number of the x32 system calls, a second set that would bypass the filter.
const foreignCalls = 0x40000000

// deniedCalls are not needed by programs and have often been used to attack the kernel.
var deniedCalls = []uint32{
	syscall.SYS_ADD_KEY, syscall.SYS_REQUEST_KEY, syscall.SYS_KEYCTL,
	syscall.SYS_PTRACE, syscall.SYS_PERF_EVENT_OPEN, syscall.SYS_PERSONALITY, syscall.SYS_MODIFY_LDT,
	syscall.SYS_MOUNT, syscall.SYS_UMOUNT2, syscall.SYS_PIVOT_ROOT,
	syscall.SYS_SWAPON, syscall.SYS_SWAPOFF, syscall.SYS_REBOOT, syscall.SYS_SYSLOG, syscall.SYS_ACCT, syscall.SYS_QUOTACTL,
	syscall.SYS_INIT_MODULE, syscall.SYS_DELETE_MODULE, syscall.SYS_KEXEC_LOAD, syscall.SYS_IOPL, syscall.SYS_IOPERM,
	304, // open_by_handle_at
	310, // process_vm_readv
	311, // process_vm_writev
	312, // kcmp
	313, // finit_module
	320, // kexec_file_load
	321, // bpf
	323, // userfaultfd
	425, // io_uring_setup
	426, // io_uring_enter
	427, // io_uring_register
	428, // open_tree
	429, // move_mount
	430, // fsopen
	431, // fsconfig
	432, // fsmount
	433, // fspick
	442, // mount_setattr
}
