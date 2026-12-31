package junos

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"

	"nemith.io/netconf"
)

// GetConfiguration requests the open database, or candidate by default.
// Filter contains trusted XML below <configuration>, for example <system/>.
// Set Compare to "rollback" and Rollback to new(uint(0)) to see pending changes.
type GetConfiguration struct {
	XMLName               xml.Name       `xml:"get-configuration"`
	Database              string         `xml:"database,attr,omitempty"` // "committed" or "candidate"
	Format                Format         `xml:"format,attr,omitempty"`
	Inherit               string         `xml:"inherit,attr,omitempty"` // "inherit" or "defaults"
	Groups                string         `xml:"groups,attr,omitempty"`
	Compare               string         `xml:"compare,attr,omitempty"`
	Rollback              *uint          `xml:"rollback,attr,omitempty"`
	ConfigurationRevision string         `xml:"configuration-revision,attr,omitempty"`
	Filter                netconf.RawXML `xml:"configuration,omitempty"`
}

func (op GetConfiguration) Call(ctx context.Context, caller netconf.Caller) ([]byte, error) {
	return read(ctx, caller, op)
}

// Decode sends the RPC and decodes the full Junos RPC reply into dst.
func (op GetConfiguration) Decode(ctx context.Context, caller netconf.Caller, dst any) error {
	return caller.Call(ctx, op, dst)
}

// OpenConfiguration selects one private or ephemeral database. Use the same
// session for all subsequent operations, including [CloseConfiguration].
type OpenConfiguration struct {
	Private           bool
	Ephemeral         bool
	EphemeralInstance string
}

func (op OpenConfiguration) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	selected := 0
	for _, enabled := range []bool{op.Private, op.Ephemeral, op.EphemeralInstance != ""} {
		if enabled {
			selected++
		}
	}
	if selected != 1 {
		return fmt.Errorf("open-configuration: select one of private, ephemeral or a named ephemeral instance")
	}
	return e.Encode(struct {
		XMLName   xml.Name      `xml:"open-configuration"`
		Private   netconf.Empty `xml:"private,omitempty"`
		Ephemeral netconf.Empty `xml:"ephemeral,omitempty"`
		Instance  string        `xml:"ephemeral-instance,omitempty"`
	}{
		Private:   netconf.Empty(op.Private),
		Ephemeral: netconf.Empty(op.Ephemeral),
		Instance:  op.EphemeralInstance,
	})
}

func (op OpenConfiguration) Call(ctx context.Context, caller netconf.Caller) error {
	return expectOKOrEmpty(ctx, caller, op)
}

// CloseConfiguration closes the open database. Uncommitted private changes are lost.
type CloseConfiguration struct {
	XMLName xml.Name `xml:"close-configuration"`
}

func (op CloseConfiguration) Call(ctx context.Context, caller netconf.Caller) error {
	return expectOKOrEmpty(ctx, caller, op)
}

// LoadConfiguration loads one source into the open database without committing.
// Supply one of XML, Config, URL or Rollback. Use XML for trusted children
// of <configuration> and Config for escaped text, set commands or JSON.
type LoadConfiguration struct {
	Action   string // "merge", "replace", "override", "update" or "set"
	Format   Format
	XML      netconf.RawXML
	Config   string
	URL      string
	Rollback *uint // zero restores the most recently committed configuration
}

func (op LoadConfiguration) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	req := struct {
		XMLName  xml.Name       `xml:"load-configuration"`
		Action   string         `xml:"action,attr,omitempty"`
		Format   Format         `xml:"format,attr,omitempty"`
		URL      string         `xml:"url,attr,omitempty"`
		Rollback *uint          `xml:"rollback,attr,omitempty"`
		XML      netconf.RawXML `xml:"configuration,omitempty"`
		Text     string         `xml:"configuration-text,omitempty"`
		Set      string         `xml:"configuration-set,omitempty"`
		JSON     string         `xml:"configuration-json,omitempty"`
	}{Action: op.Action, Format: op.Format, URL: op.URL, Rollback: op.Rollback}

	if op.Rollback != nil {
		if *op.Rollback > 49 || len(op.XML) > 0 || op.Config != "" || op.URL != "" || op.Action != "" || op.Format != "" {
			return fmt.Errorf("load-configuration: rollback must be 0..49 and used alone")
		}
		return e.Encode(req)
	}
	if len(op.XML) > 0 {
		if op.Config != "" || op.URL != "" || op.Action == "set" || (op.Format != "" && op.Format != FormatXML) {
			return fmt.Errorf("load-configuration: XML requires XML format and cannot be combined with another source or set")
		}
	} else if (op.Config == "") == (op.URL == "") {
		return fmt.Errorf("load-configuration: supply one of XML, Config or URL")
	}
	switch op.Action {
	case "set":
		if op.Format != "" && op.Format != FormatText {
			return fmt.Errorf("load-configuration: set requires text format")
		}
		req.Format = FormatText
		req.Set = op.Config
	case "", "merge", "replace", "override", "update":
		switch op.Format {
		case "", FormatXML:
			if op.Config != "" {
				return fmt.Errorf("load-configuration: use XML with netconf.RawXML for trusted markup")
			}
			req.XML = op.XML
		case FormatText:
			req.Text = op.Config
		case FormatJSON:
			req.JSON = op.Config
		default:
			return fmt.Errorf("load-configuration: unsupported format %q", op.Format)
		}
	default:
		return fmt.Errorf("load-configuration: unsupported action %q", op.Action)
	}
	return e.Encode(req)
}

func (op LoadConfiguration) Call(ctx context.Context, caller netconf.Caller) error {
	var reply struct {
		netconf.OKReply
		Results struct {
			OK         netconf.Empty     `xml:"ok"`
			ErrorCount int               `xml:"load-error-count"`
			Errors     netconf.RPCErrors `xml:"rpc-error"`
		} `xml:"load-configuration-results"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return err
	}
	results := reply.Results
	if err := (&netconf.RPCReply{RPCErrors: results.Errors}).Err(); err != nil {
		return err
	}
	if results.ErrorCount != 0 {
		return fmt.Errorf("load-configuration: device reported %d load errors", results.ErrorCount)
	}
	if !reply.OK && !results.OK {
		return fmt.Errorf("load-configuration: <ok> not received")
	}
	return nil
}

// CommitConfiguration commits immediately by default. Check requests
// validation only. ConfirmTimeout is measured in minutes on Junos.
type CommitConfiguration struct {
	Check          bool
	Confirmed      bool
	ConfirmTimeout uint
	Synchronize    bool
	Log            string
}

func (op CommitConfiguration) MarshalXML(e *xml.Encoder, _ xml.StartElement) error {
	if op.Check && op.Confirmed {
		return fmt.Errorf("commit-configuration: check and confirmed are mutually exclusive")
	}
	if op.ConfirmTimeout != 0 && !op.Confirmed {
		return fmt.Errorf("commit-configuration: confirm-timeout requires confirmed")
	}
	return e.Encode(struct {
		XMLName        xml.Name      `xml:"commit-configuration"`
		Check          netconf.Empty `xml:"check,omitempty"`
		Confirmed      netconf.Empty `xml:"confirmed,omitempty"`
		ConfirmTimeout uint          `xml:"confirm-timeout,omitempty"`
		Synchronize    netconf.Empty `xml:"synchronize,omitempty"`
		Log            string        `xml:"log,omitempty"`
	}{
		Check:          netconf.Empty(op.Check),
		Confirmed:      netconf.Empty(op.Confirmed),
		ConfirmTimeout: op.ConfirmTimeout,
		Synchronize:    netconf.Empty(op.Synchronize),
		Log:            op.Log,
	})
}

// Junos can report NETCONF rpc-errors or native xnm:errors at each level
// of the commit response.
type commitErrors struct {
	RPC    netconf.RPCErrors `xml:"rpc-error"`
	Native []struct {
		Message string `xml:"message"`
	} `xml:"error"`
}

func (e commitErrors) err() error {
	var errs []error
	if err := (&netconf.RPCReply{RPCErrors: e.RPC}).Err(); err != nil {
		errs = append(errs, err)
	}
	for _, native := range e.Native {
		if native.Message == "" {
			native.Message = "Junos reported <xnm:error>"
		}
		errs = append(errs, errors.New(native.Message))
	}
	return errors.Join(errs...)
}

// Call accepts flattened NETCONF replies and native Junos commit results.
func (op CommitConfiguration) Call(ctx context.Context, caller netconf.Caller) error {
	var reply struct {
		commitErrors
		OK      netconf.Empty `xml:"ok"`
		Results struct {
			commitErrors
			Engines []struct {
				commitErrors
				Name      string        `xml:"name"`
				Checked   netconf.Empty `xml:"commit-check-success"`
				Committed netconf.Empty `xml:"commit-success"`
			} `xml:"routing-engine"`
		} `xml:"commit-results"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return err
	}

	// A synchronized commit can report the check and the commit in separate
	// entries for the same Routing Engine. Check every entry for failures.
	failures := []error{reply.err(), reply.Results.err()}
	success := make(map[string]bool)
	for _, re := range reply.Results.Engines {
		if failure := re.err(); failure != nil {
			failures = append(failures, fmt.Errorf("%s: %w", re.Name, failure))
		}
		done := re.Committed
		if op.Check {
			done = re.Checked
		}
		success[re.Name] = success[re.Name] || bool(done)
	}
	if err := errors.Join(failures...); err != nil {
		return fmt.Errorf("commit-configuration: %w", err)
	}
	// A flattened reply has no engine results. When both forms appear,
	// each reported engine must confirm the requested operation.
	if len(success) == 0 && reply.OK {
		return nil
	}
	marker := "commit-success"
	if op.Check {
		marker = "commit-check-success"
	}
	if len(success) == 0 {
		return fmt.Errorf("commit-configuration: expected <ok> or <%s>", marker)
	}
	for name, done := range success {
		if !done {
			return fmt.Errorf("commit-configuration: %s: <%s> not received", name, marker)
		}
	}
	return nil
}

// Junos Evolved can acknowledge open-configuration and close-configuration
// with an empty rpc-reply. Reject unexpected payloads in place of <ok/>.
func expectOKOrEmpty(ctx context.Context, caller netconf.Caller, op any) error {
	var reply struct {
		netconf.OKReply
		Body string `xml:",innerxml"`
	}
	if err := caller.Call(ctx, op, &reply); err != nil {
		return err
	}
	if !reply.OK && strings.TrimSpace(reply.Body) != "" {
		return fmt.Errorf("%T: <ok> not received", op)
	}
	return nil
}
