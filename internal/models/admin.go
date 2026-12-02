package models

// AdminLogin is the admin user name and the SHA-256 of the password.
type AdminLogin struct {
	User string
	Hash [32]byte
}
