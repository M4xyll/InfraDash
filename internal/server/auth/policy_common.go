package auth

// commonPasswords holds frequent passwords (lower-cased) that satisfy the
// length rule. The list is intentionally small: it blocks the obvious choices
// attackers try first without shipping a large dictionary.
var commonPasswords = func() map[string]struct{} {
	list := []string{
		"123456789012", "1234567890123", "12345678901234", "123456789123",
		"1234567890qwerty", "098765432109", "111111111111", "123123123123",
		"121212121212", "123412341234", "000000000000", "987654321098",
		"password1234", "password12345", "password123!", "password@123",
		"passwordpassword", "password1234!", "p@ssw0rd1234", "p@ssword1234",
		"qwertyuiopas", "qwertyuiop12", "qwerty123456", "qwertyqwerty",
		"qwerty123456789", "1q2w3e4r5t6y", "1qaz2wsx3edc", "zaq12wsxcde3",
		"asdfghjkl123", "asdfasdfasdf", "zxcvbnm12345", "abcdefghijkl",
		"abc123abc123", "abcd1234abcd", "iloveyou1234", "iloveyou123!",
		"letmein12345", "letmeinplease", "welcome12345", "welcome1234!",
		"changeme1234", "changeme123!", "administrator", "administrator1",
		"admin1234567", "adminadmin12", "adminpassword", "admin@123456",
		"rootpassword", "root12345678", "superuser123", "supersecret1",
		"secretpassword", "mypassword123", "monkey123456", "dragon123456",
		"football1234", "baseball1234", "sunshine1234", "princess1234",
		"trustno1trustno1", "starwars1234", "whatever1234", "computer1234",
		"internet1234", "homelab12345", "homelabadmin", "proxmox12345",
		"infradash123", "infradash1234", "infradashadmin", "infradash!234",
		"correcthorsebatterystaple", "azertyuiop12", "azerty123456",
		"motdepasse123", "motdepasse1234", "bonjour12345", "soleil123456",
	}
	m := make(map[string]struct{}, len(list))
	for _, p := range list {
		m[p] = struct{}{}
	}
	return m
}()

// isCommonPassword reports whether the lower-cased password is in the list.
func isCommonPassword(lower string) bool {
	_, ok := commonPasswords[lower]
	return ok
}
