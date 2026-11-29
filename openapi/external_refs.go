package openapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/speakeasy-api/openapi/jsonschema/oas3"
	"github.com/speakeasy-api/openapi/references"
)

// ExternalReference describes a reference in an OpenAPI document whose target URI
// points outside the root document.
type ExternalReference struct {
	Reference references.Reference
	Location  Locations
}

// FindExternalRefs walks the OpenAPI document without performing any filesystem or
// network I/O and returns every modeled $ref whose URI component is non-empty.
//
// Inspection operates on the raw $ref strings regardless of cached resolution state
// and treats any non-empty URI (including document-local $id URIs) as external,
// matching references.ResolveOptions.DisableExternalRefs. If ctx is canceled during
// traversal, FindExternalRefs returns nil and ctx.Err().
func (o *OpenAPI) FindExternalRefs(ctx context.Context) ([]ExternalReference, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if o == nil {
		return nil, nil
	}

	var found []ExternalReference

	for item := range Walk(ctx, o) {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}

		loc := item.Location
		record := func(ref references.Reference) error { //nolint:unparam
			if ref.GetURI() != "" {
				found = append(found, ExternalReference{
					Reference: ref,
					Location:  slices.Clone(loc),
				})
			}
			return nil
		}

		_ = item.Match(Matcher{
			ReferencedPathItem: func(rpi *ReferencedPathItem) error {
				if rpi.IsReference() {
					return record(rpi.GetReference())
				}
				return nil
			},
			ReferencedParameter: func(rp *ReferencedParameter) error {
				if rp.IsReference() {
					return record(rp.GetReference())
				}
				return nil
			},
			ReferencedHeader: func(rh *ReferencedHeader) error {
				if rh.IsReference() {
					return record(rh.GetReference())
				}
				return nil
			},
			ReferencedRequestBody: func(rrb *ReferencedRequestBody) error {
				if rrb.IsReference() {
					return record(rrb.GetReference())
				}
				return nil
			},
			ReferencedExample: func(re *ReferencedExample) error {
				if re.IsReference() {
					return record(re.GetReference())
				}
				return nil
			},
			ReferencedResponse: func(rr *ReferencedResponse) error {
				if rr.IsReference() {
					return record(rr.GetReference())
				}
				return nil
			},
			ReferencedLink: func(rl *ReferencedLink) error {
				if rl.IsReference() {
					return record(rl.GetReference())
				}
				return nil
			},
			ReferencedCallback: func(rc *ReferencedCallback) error {
				if rc.IsReference() {
					return record(rc.GetReference())
				}
				return nil
			},
			ReferencedSecurityScheme: func(rss *ReferencedSecurityScheme) error {
				if rss.IsReference() {
					return record(rss.GetReference())
				}
				return nil
			},
			Schema: func(j *oas3.JSONSchema[oas3.Referenceable]) error {
				if j.IsReference() {
					return record(j.GetReference())
				}
				return nil
			},
		})
	}

	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}

	return found, nil
}

// ValidateNoExternalRefs walks the OpenAPI document without performing any
// filesystem or network I/O and returns an error wrapping
// references.ErrExternalRefNotAllowed if any modeled reference targets a non-empty URI.
func (o *OpenAPI) ValidateNoExternalRefs(ctx context.Context) error {
	extRefs, err := o.FindExternalRefs(ctx)
	if err != nil {
		return err
	}
	if len(extRefs) == 0 {
		return nil
	}

	errs := make([]error, 0, len(extRefs))
	for _, ext := range extRefs {
		if loc := ext.Location.ToJSONPointer(); loc != "" {
			errs = append(errs, fmt.Errorf("%w at %s: %s", references.ErrExternalRefNotAllowed, loc, ext.Reference))
		} else {
			errs = append(errs, fmt.Errorf("%w: %s", references.ErrExternalRefNotAllowed, ext.Reference))
		}
	}
	return errors.Join(errs...)
}
