package config

import "math/rand/v2"

// Short words keep the local address easy to read out and type with a TV remote.
// The public name is independent of the setup password and WireGuard keys.
var adjectives = [...]string{
	"airy", "aqua", "avid", "blue", "bold", "calm", "cool", "cozy",
	"cute", "deft", "even", "fair", "fast", "fine", "firm", "fond",
	"free", "glad", "gold", "good", "gray", "hale", "keen", "kind",
	"lazy", "lean", "lime", "live", "loud", "lush", "mega", "mild",
	"mint", "neat", "new", "nice", "pale", "pink", "plum", "prim",
	"pure", "rare", "red", "rich", "rosy", "ruby", "sage", "shy",
	"slim", "snug", "soft", "spry", "star", "sure", "tame", "teal",
	"tidy", "tiny", "true", "warm", "wild", "wise", "wry", "zen",
}

var animals = [...]string{
	"ant", "bass", "bat", "bear", "bee", "bird", "boar", "buck",
	"calf", "cat", "colt", "crab", "crow", "cub", "deer", "dove",
	"duck", "elk", "fawn", "fish", "fly", "foal", "fox", "frog",
	"goat", "hare", "hawk", "hen", "ibis", "jay", "kite", "kiwi",
	"koi", "lamb", "lark", "lion", "loon", "lynx", "mink", "mole",
	"moth", "mule", "newt", "orca", "owl", "ox", "pony", "pug",
	"puma", "pup", "ram", "ray", "seal", "stag", "swan", "tern",
	"toad", "tuna", "vole", "wasp", "wolf", "wren", "yak", "zebu",
}

func friendlyID() string {
	return adjectives[rand.IntN(len(adjectives))] + "-" + animals[rand.IntN(len(animals))]
}
