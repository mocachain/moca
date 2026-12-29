package upgrades

import (
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"

	storagekeeper "github.com/mocachain/moca/v2/x/storage/keeper"
	storagetypes "github.com/mocachain/moca/v2/x/storage/types"
)

// SetMaxObjectFolderDepth gives max_object_folder_depth its default in storage params that are
// stored without it. The other params stay as they are.
func SetMaxObjectFolderDepth(ctx sdk.Context, k storagekeeper.Keeper) error {
	params := k.GetParams(ctx)
	if params.MaxObjectFolderDepth != 0 {
		return nil
	}
	params.MaxObjectFolderDepth = storagetypes.DefaultMaxObjectFolderDepth
	if err := k.SetParams(ctx, params); err != nil {
		return fmt.Errorf("set max_object_folder_depth: %w", err)
	}
	return nil
}
