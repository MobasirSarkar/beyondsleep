package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/doctor"
	"github.com/MobasirSarkar/beyondsleep/internal/pack"
	"github.com/MobasirSarkar/beyondsleep/pkg/proc"
	"github.com/MobasirSarkar/beyondsleep/pkg/sandbox"
)

func doctorCommand(ctx context.Context, args []string, out io.Writer) error {
	flags, err := parseFlags(commandDoctor, args, func(*flag.FlagSet) {})
	if err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return &UsageError{Message: "doctor takes no arguments; run it inside the base repo"}
	}
	base, err := os.Getwd()
	if err != nil {
		return err
	}
	broken, err := doctor.Print(out, doctor.Run(ctx, doctor.Request{
		Base:    base,
		Load:    func() (config.Config, error) { return loadConfig(defaultConfig) },
		Packs:   func(settings config.Config) error { return tryPacks(base, settings) },
		Sandbox: sandbox.Check(ctx),
		Env:     proc.AllowedEnv(os.LookupEnv),
		Git:     gitBinary,
		GH:      ghBinary,
		Claude:  claudeBinary,
		Python:  pythonBinary,
	}))
	if err != nil {
		return err
	}
	if broken > 0 {
		return fmt.Errorf("doctor: %d to fix before a mission can run", broken)
	}
	return nil
}

// tryPacks loads the packs as serve does, into a folder of its own: a running
// serve keeps the joined guidance in its state folder.
func tryPacks(base string, settings config.Config) error {
	scratch, err := os.MkdirTemp("", "beyond-doctor-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	_, err = pack.Loader{Base: base, Dirs: settings.Packs, State: scratch}.Load()
	return err
}
