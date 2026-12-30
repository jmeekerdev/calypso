# Creates a network with one more machine in it, 10.99.0.2.
ip netns add elsewhere
ip link add outside type veth peer name inside netns elsewhere
ip address add 10.99.0.1/24 dev outside
ip link set outside up
ip -n elsewhere address add 10.99.0.2/24 dev inside
ip -n elsewhere link set inside up
