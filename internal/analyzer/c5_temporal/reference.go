package c5

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// reference is the commit from which staleness and the time windows count.
type reference struct {
	revision string // where git log starts
	date     time.Time
}

// findReference returns the last commit that does not only change lock files. A bot can update
// them for years after everyone has left, and then the repository would look fresh.
//
// It returns nil if all commits that git listed change only lock files, whether the history
// ends there, a shallow clone hides the rest or the search was cut off. C5 has no score then. Those commits count in no metric,
// so they would get the full 10 points, and the date of the last other change is not known.
//
// If git listed no commit at all, today stands in for the date of HEAD.
// The warning says why there is no reference or why it is today. It is empty if all went well.
func findReference(rootDir string, today time.Time, limit time.Duration) (*reference, string) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	var search referenceSearch
	err := search.run(ctx, rootDir)
	found, shallow := search.found, false
	if found != nil && search.searched > 1 && found.parents == 0 {
		shallow, err = isShallow(ctx, rootDir)
	}

	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	switch {
	case search.searched == 0:
		return &reference{"HEAD", today}, todayWarning(err, timedOut, limit)
	case err != nil:
		return nil, searchWarning(err, timedOut, limit, search.searched)
	case shallow:
		// The oldest commit of a shallow clone seems to add all files. What it really changed is
		// not known. If it is HEAD, it still counts, because nothing says that it is a lock file.
		return nil, fmt.Sprintf("the last commit that changes more than lock files is not known, because "+
			"this clone is shallow. Commits searched: %d. C5 has no score. It needs more of the history, "+
			"for example with git fetch --unshallow.", search.searched)
	case found == nil:
		return nil, "no commit changes anything but lock files, which do not count. C5 has no score."
	}

	date, err := strconv.ParseInt(found.stamp, 10, 64)
	if err != nil {
		return &reference{found.Hash, today}, todayWarning(err, false, limit)
	}
	return &reference{found.Hash, time.Unix(date, 0)}, ""
}

// isShallow tells whether the history of the clone ends before its real beginning.
func isShallow(ctx context.Context, rootDir string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--is-shallow-repository")
	cmd.Dir = rootDir
	output, err := cmd.Output()
	return strings.TrimSpace(string(output)) == "true", err
}

// referenceCommand lists the commits from HEAD backwards with the names of their files.
//
//   - A merge shows what it brings into the branch, and the branch it merges is not followed
//     (--first-parent, and -m for git before 2.31). So a merge counts with its own date if it
//     brings in other changes, and one that only brings in lock files is skipped as a whole.
//     The setting replaces that of the user, which can hide the files of a merge.
//   - Only names are read, not the contents. This is fast, and a clone without the contents
//     (--filter=blob:none) has to fetch nothing. A search for renames would need them.
func referenceCommand(ctx context.Context, rootDir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", "-c", "log.diffMerges=first-parent", "log",
		"--first-parent", "-m",
		"--root", // also show the files of the first commit
		"--name-status",
		"--no-renames",
		"--format=%H %at %P",
	)
	cmd.Dir = rootDir
	return cmd
}

// listedCommit is a commit in the output of referenceCommand.
type listedCommit struct {
	commitInfo
	stamp   string // the date, as git printed it
	parents int
}

// referenceSearch reads commits until one counts.
type referenceSearch struct {
	commit     *listedCommit // the last one read
	emptyMerge *listedCommit // the merge without files that came right after it, if any
	searched   int           // commits read, with the last one
	found      *listedCommit // the one that counts
}

// run searches the history from HEAD backwards. Without an error it was successful, or it has
// read the whole history.
func (s *referenceSearch) run(ctx context.Context, rootDir string) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	err := readGit(referenceCommand(ctx, rootDir), stop, func(output io.Reader) error {
		err := s.read(output)
		if s.found != nil {
			stop() // the rest of the history is not needed
		}
		return err
	})
	switch {
	case s.found != nil:
		return nil
	case err != nil:
		return err
	case s.commit == nil:
		return errors.New("git log shows no commit")
	}
	s.decide() // on the first commit of the history, which is complete now
	return nil
}

// read takes the output of referenceCommand. It can end without a commit that counts,
// and only the caller knows then whether the last commit is complete.
func (s *referenceSearch) read(output io.Reader) error {
	scanner := bufio.NewScanner(output)
	scanner.Split(completeLines)
	for s.found == nil && scanner.Scan() {
		line := scanner.Text()
		if _, path, isFile := strings.Cut(line, "\t"); isFile {
			if s.commit != nil {
				s.commit.addFile(fileChange{Path: path})
				if s.commit.hasOtherFile {
					s.decide()
				}
			}
			continue
		}
		hash, rest, _ := strings.Cut(line, " ")
		if len(hash) < gitSHAMinLength {
			continue // a blank line
		}
		if s.commit != nil {
			s.decide()
		}
		stamp, parents, _ := strings.Cut(rest, " ")
		s.commit = &listedCommit{commitInfo{Hash: hash}, stamp, len(strings.Fields(parents))}
		s.searched++
	}
	return scanner.Err()
}

// decide settles whether the last commit counts, after all its files were read. A commit that
// only changes lock files does not. A merge without files brings in what the branch had
// before, so it counts only if the commit before it does. Then it is the later one of the two.
func (s *referenceSearch) decide() {
	noFiles := !s.commit.hasLockFile && !s.commit.hasOtherFile
	switch {
	case s.commit.onlyLockFiles():
		s.emptyMerge = nil
	case noFiles && s.commit.parents > 1:
		s.emptyMerge = cmp.Or(s.emptyMerge, s.commit)
	default:
		s.found = cmp.Or(s.emptyMerge, s.commit)
	}
}

// completeLines splits into lines and drops an end without a line break: if git was
// stopped, the last path can be cut short and no longer look like a lock file.
func completeLines(data []byte, _ bool) (int, []byte, error) {
	return bufio.ScanLines(data, false)
}

// todayWarning says that the date of the last commit is missing and today's date is used.
func todayWarning(err error, timedOut bool, limit time.Duration) string {
	cause := fmt.Sprintf("could not be read (%v)", err)
	if timedOut {
		cause = fmt.Sprintf("was not read within %g seconds", limit.Seconds())
	}
	return fmt.Sprintf("the date of the last commit %s. Today's date was used, so a repository "+
		"without commits in the last %d months gets no C5 score instead of a lower one. %s",
		cause, defaultAnalysisMonths, scoreCanDiffer)
}

// searchWarning says that the search ended after some commits, none of which counts.
func searchWarning(err error, timedOut bool, limit time.Duration, searched int) string {
	cause := fmt.Sprintf("could not be found (git log: %v)", err)
	if timedOut {
		cause = fmt.Sprintf("was not found within %g seconds", limit.Seconds())
	}
	return fmt.Sprintf("the last commit that changes more than lock files %s. Commits searched: %d. "+
		"C5 has no score in this run. %s", cause, searched, scoreCanDiffer)
}
