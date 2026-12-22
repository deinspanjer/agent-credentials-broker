//go:build studio

package studio

import (
	"bytes"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func (s library) syncRepairCopy(view workView, before, repaired []byte, personal []Personal) bool {
	dir, err := openWorkArea(s.clone, false, recipeHandoffParts(view.Site, view.Name)...)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	defer dir.Close()
	current, err := readRegularAt(dir, "recipe.json", maxRecipeSize)
	if err != nil {
		return !errors.Is(err, os.ErrNotExist)
	}
	if !bytes.Equal(current, before) {
		return true
	}
	if _, refusal, err := checkHandoffRecipe(view, repaired, personal, locatorField); err != nil || refusal != nil {
		return true
	}
	return swapRepairCopy(dir, before, repaired, renameRecipeSwap)
}

func renameRecipeSwap(parent int, staged string) error {
	return unix.RenameatxNp(parent, staged, parent, "recipe.json", unix.RENAME_SWAP)
}

type copyNode struct {
	device int32
	inode  uint64
}

func copyNodeAt(parent int, name string) (copyNode, error) {
	var info unix.Stat_t
	err := unix.Fstatat(parent, name, &info, unix.AT_SYMLINK_NOFOLLOW)
	return copyNode{info.Dev, info.Ino}, err
}

func swapRepairCopy(dir *os.File, before, repaired []byte, swap func(int, string) error) (differs bool) {
	staged, err := stageFile(dir, repaired)
	if err != nil {
		return true
	}
	fd := int(dir.Fd())
	remove := true
	defer func() {
		if remove {
			_ = unix.Unlinkat(fd, staged, 0)
		}
	}()
	expected, err := copyNodeAt(fd, staged)
	if err != nil || swap(fd, staged) != nil {
		return true
	}
	old, err := readRegularAt(dir, staged, maxRecipeSize)
	if err == nil && bytes.Equal(old, before) {
		current, err := copyNodeAt(fd, "recipe.json")
		return err != nil || current != expected
	}
	// Each swap preserves both names, including a save that wins the race
	// between checking the live name and restoring what it displaced.
	remove = false
	expectedBytes := repaired
	for range 4 {
		current, err := copyNodeAt(fd, "recipe.json")
		if err != nil {
			break
		}
		if current != expected {
			remove = true // A newer rename is already at the work-area path.
			break
		}
		currentBytes, err := readRegularAt(dir, "recipe.json", maxRecipeSize)
		if err != nil {
			break
		}
		if !bytes.Equal(currentBytes, expectedBytes) {
			remove = true // A program saved in place to the live file.
			break
		}
		restore, err := copyNodeAt(fd, staged)
		if err != nil {
			break
		}
		restoreBytes, err := readRegularAt(dir, staged, maxRecipeSize)
		if err != nil || len(restoreBytes) > maxRecipeSize || swap(fd, staged) != nil {
			break
		}
		displaced, err := copyNodeAt(fd, staged)
		if err != nil {
			break
		}
		if displaced == expected {
			displacedBytes, err := readRegularAt(dir, staged, maxRecipeSize)
			if err != nil {
				break
			}
			if bytes.Equal(displacedBytes, expectedBytes) {
				remove = true
				break
			}
		}
		expected = restore
		expectedBytes = restoreBytes
	}
	return true
}
