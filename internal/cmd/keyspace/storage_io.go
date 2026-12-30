package keyspace

import (
	"fmt"

	ps "github.com/planetscale/cli/internal/planetscale"
	"github.com/spf13/cobra"
)

const awsDiskChangeLimit = "Applied asynchronously without replacing disks. AWS allows up to 4 changes per disk in a rolling 24 hours, each only after the previous one finishes, so further disk changes, including automatic disk growth, can be delayed."

// storageIOFlags are the flags that set or reset the IOPS and throughput of
// one group of disks. The flag names are --<name>-iops, --<name>-throughput,
// --reset-<name>-iops and --reset-<name>-throughput.
type storageIOFlags struct {
	name            string
	iops            int64
	throughput      int64
	resetIOPS       bool
	resetThroughput bool
}

// register adds the flags to cmd, which must already have an --interactive
// flag. disks and field name the disks and the API object in the help text.
func (f *storageIOFlags) register(cmd *cobra.Command, disks, field string) {
	iops, throughput := f.name+"-iops", f.name+"-throughput"
	resetIOPS, resetThroughput := "reset-"+iops, "reset-"+throughput

	cmd.Flags().Int64Var(&f.iops, iops, 0, fmt.Sprintf("The provisioned IOPS for each %s. Only available on AWS gp3 disks when configurable disk I/O is enabled for the organization. At least 3000. The current maximum depends on the smallest disk and on whether larger cluster sizes are enabled for the organization; 'keyspace settings --format json' shows it as max_storage_iops under %s. %s", disks, field, awsDiskChangeLimit))
	cmd.Flags().Int64Var(&f.throughput, throughput, 0, fmt.Sprintf("The provisioned throughput in MiB/s for each %s. Only available on AWS gp3 disks when configurable disk I/O is enabled for the organization. At least 125, and at most 0.25 MiB/s per provisioned IOPS, up to 2000. %s", disks, awsDiskChangeLimit))
	cmd.Flags().BoolVar(&f.resetIOPS, resetIOPS, false, fmt.Sprintf("Clear the IOPS override for each %s so the storage class default applies.", disks))
	cmd.Flags().BoolVar(&f.resetThroughput, resetThroughput, false, fmt.Sprintf("Clear the throughput override for each %s so the storage class default applies.", disks))

	cmd.MarkFlagsMutuallyExclusive(iops, resetIOPS)
	cmd.MarkFlagsMutuallyExclusive(throughput, resetThroughput)

	for _, flag := range []string{iops, throughput, resetIOPS, resetThroughput} {
		// Configurable disk IOPS and throughput are behind a feature flag on
		// the API. Keep these flags hidden until that feature flag is fully
		// rolled out.
		_ = cmd.Flags().MarkHidden(flag)

		// The interactive form does not cover IOPS and throughput. These flags
		// are new, so unlike the older flags they are rejected with
		// --interactive instead of ignored.
		cmd.MarkFlagsMutuallyExclusive("interactive", flag)
	}
}

func (f *storageIOFlags) iopsChanged(cmd *cobra.Command) bool {
	return cmd.Flags().Changed(f.name + "-iops")
}

func (f *storageIOFlags) throughputChanged(cmd *cobra.Command) bool {
	return cmd.Flags().Changed(f.name + "-throughput")
}

func (f *storageIOFlags) changed(cmd *cobra.Command) bool {
	return f.iopsChanged(cmd) || f.throughputChanged(cmd) || f.resetIOPS || f.resetThroughput
}

func (f *storageIOFlags) validate(cmd *cobra.Command) error {
	if f.iopsChanged(cmd) && f.iops <= 0 {
		return fmt.Errorf("--%s-iops must be greater than 0", f.name)
	}
	if f.throughputChanged(cmd) && f.throughput <= 0 {
		return fmt.Errorf("--%s-throughput must be greater than 0", f.name)
	}
	return nil
}

// apply copies the requested values to update. Values that are left out keep
// their current values.
func (f *storageIOFlags) apply(cmd *cobra.Command, update *ps.KeyspaceStorageUpdate) {
	if f.iopsChanged(cmd) {
		update.StorageIOPS = &f.iops
	}
	if f.throughputChanged(cmd) {
		update.StorageThroughputMiBs = &f.throughput
	}
	update.ResetStorageIOPS = f.resetIOPS
	update.ResetStorageThroughputMiBs = f.resetThroughput
}

// checkApplied returns an error when io, as returned by the API, does not have
// the requested values. The API ignores IOPS and throughput for organizations
// without configurable disk I/O and still answers with success, but then
// leaves io_configurable out.
func (f *storageIOFlags) checkApplied(cmd *cobra.Command, io *ps.KeyspaceStorageIO) error {
	if io == nil {
		io = &ps.KeyspaceStorageIO{}
	}

	// A nil want is a reset to the storage class default. The CLI does not
	// know the default, and it is null for storage without the setting.
	check := func(flag string, want, got *int64) error {
		if io.IOConfigurable == nil || (want != nil && got == nil) {
			return fmt.Errorf("--%s was not applied: configurable disk IOPS and throughput are not enabled for this keyspace. Any other requested settings were applied", flag)
		}
		if want != nil && *got != *want {
			return fmt.Errorf("--%s was not applied: the keyspace reports %d instead of %d. Any other requested settings were applied", flag, *got, *want)
		}
		return nil
	}

	if f.iopsChanged(cmd) {
		if err := check(f.name+"-iops", &f.iops, io.StorageIOPS); err != nil {
			return err
		}
	}
	if f.throughputChanged(cmd) {
		if err := check(f.name+"-throughput", &f.throughput, io.StorageThroughputMiBs); err != nil {
			return err
		}
	}
	if f.resetIOPS {
		if err := check("reset-"+f.name+"-iops", nil, io.StorageIOPS); err != nil {
			return err
		}
	}
	if f.resetThroughput {
		return check("reset-"+f.name+"-throughput", nil, io.StorageThroughputMiBs)
	}
	return nil
}
