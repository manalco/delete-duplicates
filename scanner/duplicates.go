package scanner

import "sort"

// DuplicateGroup holds files with identical SHA256 hashes, newest first.
type DuplicateGroup struct {
	Hash  string
	Files []FileInfo
}

// FindDuplicates returns groups of files sharing the same hash (2+ files only),
// sorted newest→oldest by ModTime within each group.
func FindDuplicates(files []FileInfo) []DuplicateGroup {
	byHash := make(map[string][]FileInfo)
	for _, f := range files {
		byHash[f.Hash] = append(byHash[f.Hash], f)
	}

	var groups []DuplicateGroup
	for hash, group := range byHash {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			return group[i].ModTime.After(group[j].ModTime)
		})
		groups = append(groups, DuplicateGroup{Hash: hash, Files: group})
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Files[0].ModTime.After(groups[j].Files[0].ModTime)
	})
	return groups
}

// FindTies returns groups where the two newest files share the same ModTime.
func FindTies(groups []DuplicateGroup) []DuplicateGroup {
	var tied []DuplicateGroup
	for _, g := range groups {
		if len(g.Files) >= 2 && g.Files[0].ModTime.Equal(g.Files[1].ModTime) {
			tied = append(tied, g)
		}
	}
	return tied
}
