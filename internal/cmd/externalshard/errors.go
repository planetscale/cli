package externalshard

import (
	"fmt"

	"github.com/planetscale/cli/internal/cmdutil"
	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/planetscale/cli/internal/printer"
)

func handleError(err error, database, branch, shard string) error {
	if cmdutil.ErrCode(err) != ps.ErrNotFound {
		return cmdutil.HandleError(err)
	}

	if shard != "" {
		return fmt.Errorf("external shard %s does not exist in branch %s of database %s",
			printer.BoldBlue(shard), printer.BoldBlue(branch), printer.BoldBlue(database))
	}

	return fmt.Errorf("external shards are not available for branch %s of database %s, or the database or branch does not exist",
		printer.BoldBlue(branch), printer.BoldBlue(database))
}
