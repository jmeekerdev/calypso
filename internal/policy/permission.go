package policy

// Permission is something that an application can do only if the policy declares it.
type Permission string

// Permissions that applications can request.
const (
	NetworkClient Permission = "network.client"
	NetworkServer Permission = "network.server"
	// NetworkHosts lets it reach the hosts of the configuration through a proxy, and others once the user agrees.
	NetworkHosts Permission = "network.hosts"
	// NetworkInterfaces tells about the network cards, their addresses and changes of the network.
	NetworkInterfaces Permission = "network.interfaces"
	AudioPlayback     Permission = "audio.playback"
	Microphone        Permission = "microphone"
	Camera            Permission = "camera"
	Location          Permission = "location"
	ScreenCapture     Permission = "screen.capture"
	// X11 gives the application an X server of its own.
	X11 Permission = "x11"
	// InnerSandbox lets browsers isolate web pages with namespaces.
	InnerSandbox Permission = "sandbox.inner"
	GPUGraphics  Permission = "gpu.graphics"
	GPUCompute   Permission = "gpu.compute"
	NPU          Permission = "npu"
	// OpenLinks opens web links in other programs without a question.
	OpenLinks Permission = "links.open"
	// Terminal gives the application a terminal of its own, or whatever else its input is.
	Terminal Permission = "terminal"
	// CurrentFolder lends the application the folder in which it is started.
	CurrentFolder Permission = "folder.current"
	// WriteGit lets it change the Git repository there, whose settings name programs that the user's own Git runs.
	WriteGit Permission = "git.write"
	// DevelopmentTools shows it the tools of the shell of "nix develop" in which it is started.
	DevelopmentTools Permission = "tools.develop"
)

// Asks reports whether a person has to agree before an application uses the permission for the first time.
func (p Permission) Asks() bool {
	return p == Microphone || p == Camera || p == Location || p == ScreenCapture
}

var permissions = []Permission{
	NetworkClient, NetworkServer, NetworkHosts, NetworkInterfaces, AudioPlayback, Microphone, Camera, Location, ScreenCapture, X11, InnerSandbox, GPUGraphics, GPUCompute, NPU, OpenLinks, Terminal, CurrentFolder, WriteGit, DevelopmentTools,
}
