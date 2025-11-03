package commandreg

import (
	"fmt"

	"github.com/kousha/gometa/modules/cli"
)

// Generator generates framework-specific CLI code
type Generator interface {
	// GenerateCommand generates command definition code
	GenerateCommand(cmd *cli.Command) (string, error)

	// GenerateFlags generates flag definition code
	GenerateFlags(cmdName string, flags []*cli.Flag) (string, error)

	// GenerateSubcommands generates subcommand registration code
	GenerateSubcommands(parentName string, cmds []*cli.Command) (string, error)

	// GenerateInit generates init() function code
	GenerateInit(rootCmd string, commands []*cli.Command) (string, error)

	// GenerateRoot generates root command code
	GenerateRoot() (string, error)

	// GetImports returns required imports for framework
	GetImports() []string

	// GetFrameworkName returns the framework name
	GetFrameworkName() string
}

// NewGenerator creates a framework-specific generator
func NewGenerator(framework Framework) (Generator, error) {
	switch framework {
	case FrameworkCobra:
		return NewCobraGenerator(), nil
	case FrameworkUrfave:
		return NewUrfaveGenerator(), nil
	case FrameworkKingpin:
		return NewKingpinGenerator(), nil
	case FrameworkGeneric:
		return NewGenericGenerator(), nil
	default:
		return nil, fmt.Errorf("unsupported framework: %s", framework)
	}
}
