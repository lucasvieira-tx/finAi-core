// Package version expõe a versão do binário, injetada em build via -ldflags.
package version

// Version é sobrescrita em build: -ldflags "-X github.com/lucasvieira-tx/finAi-core/internal/version.Version=0.2.0".
var Version = "dev"
