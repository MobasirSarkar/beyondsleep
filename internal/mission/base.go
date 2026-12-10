package mission

import "github.com/MobasirSarkar/beyondsleep/internal/repo"

//sumtype:decl
type Base interface{ isBase() }

type UseRepoBase struct{}

type UseBranch struct{ Branch repo.Branch }

func (UseRepoBase) isBase() {}
func (UseBranch) isBase()   {}
