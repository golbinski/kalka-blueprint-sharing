// Package skills embeds what kalka gives to agents (spec 6.13): the agent
// guide, a review on request, and how to write a walkthrough. Each is an agent skill, a folder with a
// SKILL.md, and can be used unchanged.
package skills

import "embed"

// Files holds each skill as <name>/SKILL.md.
//
//go:embed */SKILL.md
var Files embed.FS

// FileName is the name of the guide's file, as of every skill's.
const FileName = "SKILL.md"

// Guide is the agent guide.
func Guide() []byte {
	b, err := Files.ReadFile("kalka/" + FileName)
	if err != nil {
		panic(err) // it is embedded
	}
	return b
}
