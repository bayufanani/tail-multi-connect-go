package profile

type Device struct {
	Name, DNS, IPv4, IPv6, OS         string
	Online, Conflict, Duplicate, Self bool
}

type Status struct {
	Active                      bool
	State, Message, Login, User string
	Devices                     []Device
}
