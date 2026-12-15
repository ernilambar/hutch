// Package app holds the application name and every value derived from it.
// Renaming the application means changing this file only.
package app

const (
	// Name is the binary and command name.
	Name = "hutch"

	// EnvHome is the environment variable that overrides the config and data root.
	EnvHome = "HUTCH_HOME"

	// DirName is the directory name used under the XDG config and data roots.
	DirName = Name

	// RefNamespace is the git ref prefix for fetched PR heads and bases.
	RefNamespace = "refs/" + Name + "/"

	// TempPrefix is the prefix for temporary worktree directories.
	TempPrefix = Name + "-pr-"

	// SkillName is the name of the bundled review skill.
	SkillName = Name + "-review"

	// Author is the project author.
	Author = "Nilambar Sharma"

	// AuthorURL is the project author's website.
	AuthorURL = "https://nilambar.net/"
)
