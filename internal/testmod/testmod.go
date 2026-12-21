// Package testmod is the Test module of rl test (DR-0059): the record a test
// takes and the procedures that write to it, after Go's testing.T. The
// results live in Go; a Test.T record holds only an id into the table the
// runner reads after each test.
//
// Test is not in the default session. rl test registers it.
package testmod

import (
	"errors"

	"github.com/rsdoiel/rl/internal/modules"
)

// ErrStopped is what a procedure that ends a test returns. The host turns a
// plain Go error into rl error 24 and traps the test; the runner tells that
// stop from a real trap by Result.Stopped, not by the error.
var ErrStopped = errors.New("test stopped")

/** Result is what one test did.
 *
 * Fields:
 *   Failed — Test.error, Test.fatal, Test.fail or Test.fail-now was called
 *   Skipped — Test.skip was called
 *   Stopped — a procedure ended the test by trapping it: Test.fatal,
 *     Test.fail-now or Test.skip
 *   Lines — what the test recorded, in order: each message of Test.error,
 *     Test.fatal and Test.log, and the reason of Test.skip
 */
type Result struct {
	Failed  bool
	Skipped bool
	Stopped bool
	Lines   []string
}

/** State is the table of tests that have been started. The runner makes one
 * per run and registers its Module.
 */
type State struct {
	results []*Result
}

/** New makes an empty State.
 *
 * Example:
 *   st := testmod.New()
 */
func New() *State { return &State{} }

/** Begin starts a test: it adds an empty Result and gives its id, the field of
 * the Test.T record to pass to the test, and the Result to read afterwards.
 *
 * Example:
 *   id, r := st.Begin()
 *   _, err := s.Call("Name.test-x", rl.Record{Type: "Test.T", Fields: []any{id}})
 */
func (s *State) Begin() (int64, *Result) {
	r := &Result{}
	s.results = append(s.results, r)
	return int64(len(s.results) - 1), r
}

func (s *State) of(v modules.Value) (*Result, error) {
	f, err := v.Field(0)
	if err != nil {
		return nil, err
	}
	id, err := f.Int()
	if err != nil {
		return nil, err
	}
	if id < 0 || id >= int64(len(s.results)) {
		return nil, &modules.RLError{Code: 12, Value: f} // a record the program made up
	}
	return s.results[id], nil
}

/** Module gives the Test module working on the state: the type T and the
 * procedures error, fatal, log, fail, fail-now, failed? and skip.
 *
 * Example:
 *   err := s.Register(st.Module())
 */
func (s *State) Module() modules.Module {
	// message is a procedure of the test record and a string
	message := func(stop, fail bool, add func(*Result, string)) modules.Func {
		return func(c *modules.Call, a []modules.Value) (modules.Value, error) {
			r, err := s.of(a[0])
			if err != nil {
				return modules.Value{}, err
			}
			text, err := a[1].String()
			if err != nil {
				return modules.Value{}, err
			}
			add(r, text)
			if fail {
				r.Failed = true
			}
			if stop {
				r.Stopped = true
				return modules.Value{}, ErrStopped
			}
			return c.Unspecified(), nil
		}
	}
	line := func(r *Result, text string) { r.Lines = append(r.Lines, text) }
	skip := func(r *Result, text string) { r.Skipped = true; r.Lines = append(r.Lines, text) }
	// plain is a procedure of the test record alone
	plain := func(stop bool, do func(*Result)) modules.Func {
		return func(c *modules.Call, a []modules.Value) (modules.Value, error) {
			r, err := s.of(a[0])
			if err != nil {
				return modules.Value{}, err
			}
			do(r)
			if stop {
				r.Stopped = true
				return modules.Value{}, ErrStopped
			}
			return c.Unspecified(), nil
		}
	}
	return modules.Module{
		Name:  "Test",
		Types: []modules.Type{{Name: "T", Fields: []string{"id"}}},
		Exports: []modules.Export{
			{Name: "error", Argc: 2, Fn: message(false, true, line)},
			{Name: "fatal", Argc: 2, Fn: message(true, true, line)},
			{Name: "log", Argc: 2, Fn: message(false, false, line)},
			{Name: "skip", Argc: 2, Fn: message(true, false, skip)},
			{Name: "fail", Argc: 1, Fn: plain(false, func(r *Result) { r.Failed = true })},
			{Name: "fail-now", Argc: 1, Fn: plain(true, func(r *Result) { r.Failed = true })},
			{Name: "failed?", Argc: 1, Fn: func(c *modules.Call, a []modules.Value) (modules.Value, error) {
				r, err := s.of(a[0])
				if err != nil {
					return modules.Value{}, err
				}
				return c.Bool(r.Failed), nil
			}},
		},
	}
}
