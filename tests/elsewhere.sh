# Creates a network with one more machine in it, 10.99.0.2.
ip netns add elsewhere
ip link add outside type veth peer name inside netns elsewhere
ip address add 10.99.0.1/24 dev outside
ip link set outside up
ip -n elsewhere address add 10.99.0.2/24 dev inside
ip -n elsewhere link set inside up
# Another address of it is not in the local network.
ip -n elsewhere address add 198.51.100.2/32 dev inside
ip route add 198.51.100.2 via 10.99.0.2
