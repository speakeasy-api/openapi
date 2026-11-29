package openapi_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/speakeasy-api/openapi/jsonschema/oas3"
	"github.com/speakeasy-api/openapi/openapi"
	"github.com/speakeasy-api/openapi/references"
	"github.com/speakeasy-api/openapi/sequencedmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAPI_FindExternalRefs_And_ValidateNoExternalRefs(t *testing.T) {
	t.Parallel()

	type expectedExternalRef struct {
		ref      references.Reference
		location string
	}

	tests := []struct {
		name         string
		spec         string
		expectedRefs []expectedExternalRef
	}{
		{
			name: "self-contained document with internal references and literal examples",
			spec: `openapi: 3.1.0
info:
  title: Pet API
  version: 1.0.0
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              example:
                $ref: "https://example.com/literal-example.yaml"
              schema:
                $ref: "#/components/schemas/properties"
components:
  schemas:
    properties:
      type: object
      examples:
        - $ref: "https://example.com/literal-array-example.yaml"
      default:
        $ref: "./literal-default.yaml"
      properties:
        $ref:
          type: string
        nested:
          $ref: "#/components/schemas/Pet"
    Pet:
      type: object
      x-custom-meta:
        $ref: "https://example.com/extension-value.yaml"
      properties:
        id:
          type: string
`,
			expectedRefs: nil,
		},
		{
			name: "remote HTTP schema reference",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: "https://example.com/schemas/pet.yaml#/Pet"
`,
			expectedRefs: []expectedExternalRef{
				{ref: "https://example.com/schemas/pet.yaml#/Pet", location: "/paths/~1pets/get/responses/200/content/application~1json/schema"},
			},
		},
		{
			name: "relative file pathItem reference",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
paths:
  /pets:
    $ref: "./paths/pets.yaml"
`,
			expectedRefs: []expectedExternalRef{
				{ref: "./paths/pets.yaml", location: "/paths/~1pets"},
			},
		},
		{
			name: "external references across component and operation reference types",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
paths:
  /pets:
    post:
      operationId: createPet
      parameters:
        - $ref: "./params.yaml#/PageParam"
      requestBody:
        $ref: "file:///tmp/request.yaml#/CreatePet"
      responses:
        "200":
          $ref: "./responses.yaml#/PetResponse"
components:
  headers:
    XRate:
      $ref: "./headers.yaml#/XRate"
  examples:
    SamplePet:
      $ref: "./examples.yaml#/SamplePet"
  links:
    NextPage:
      $ref: "./links.yaml#/NextPage"
  callbacks:
    OnEvent:
      $ref: "./callbacks.yaml#/OnEvent"
  securitySchemes:
    ApiKey:
      $ref: "./security.yaml#/ApiKey"
`,
			expectedRefs: []expectedExternalRef{
				{ref: "./params.yaml#/PageParam", location: "/paths/~1pets/post/parameters/0"},
				{ref: "file:///tmp/request.yaml#/CreatePet", location: "/paths/~1pets/post/requestBody"},
				{ref: "./responses.yaml#/PetResponse", location: "/paths/~1pets/post/responses/200"},
				{ref: "./headers.yaml#/XRate", location: "/components/headers/XRate"},
				{ref: "./examples.yaml#/SamplePet", location: "/components/examples/SamplePet"},
				{ref: "./links.yaml#/NextPage", location: "/components/links/NextPage"},
				{ref: "./callbacks.yaml#/OnEvent", location: "/components/callbacks/OnEvent"},
				{ref: "./security.yaml#/ApiKey", location: "/components/securitySchemes/ApiKey"},
			},
		},
		{
			name: "YAML alias referencing external URI",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
x-shared-ref: &sharedRef "https://example.com/schemas/shared.yaml"
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                $ref: *sharedRef
`,
			expectedRefs: []expectedExternalRef{
				{ref: "https://example.com/schemas/shared.yaml", location: "/paths/~1pets/get/responses/200/content/application~1json/schema"},
			},
		},
		{
			name: "YAML merge key merging external reference into schema",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          description: ok
          content:
            application/json:
              example: &template
                $ref: "https://example.com/schemas/merged.yaml"
              schema:
                <<: *template
`,
			expectedRefs: []expectedExternalRef{
				{ref: "https://example.com/schemas/merged.yaml", location: "/paths/~1pets/get/responses/200/content/application~1json/schema"},
			},
		},
		{
			name: "YAML merge key merging external reference into response",
			spec: `openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
x-response-template: &respTemplate
  $ref: "https://example.com/responses/pet.yaml"
paths:
  /pets:
    get:
      operationId: listPets
      responses:
        "200":
          <<: *respTemplate
`,
			expectedRefs: []expectedExternalRef{
				{ref: "https://example.com/responses/pet.yaml", location: "/paths/~1pets/get/responses/200"},
			},
		},
		{
			name: "JSON unicode-escaped $ref key",
			spec: `{"openapi":"3.0.3","info":{"title":"Pet API","version":"1.0.0"},"components":{"schemas":{"Pet":{"\u0024ref":"https://example.com/schemas/pet.json"}}}}`,
			expectedRefs: []expectedExternalRef{
				{ref: "https://example.com/schemas/pet.json", location: "/components/schemas/Pet"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			doc, _, err := openapi.Unmarshal(ctx, bytes.NewReader([]byte(tt.spec)), openapi.WithSkipValidation())
			require.NoError(t, err)

			found, findErr := doc.FindExternalRefs(ctx)
			require.NoError(t, findErr)
			got := make([]expectedExternalRef, 0, len(found))
			for _, item := range found {
				got = append(got, expectedExternalRef{
					ref:      item.Reference,
					location: string(item.Location.ToJSONPointer()),
				})
			}

			if len(tt.expectedRefs) == 0 {
				assert.Empty(t, got)
				require.NoError(t, doc.ValidateNoExternalRefs(ctx))
			} else {
				assert.ElementsMatch(t, tt.expectedRefs, got)
				valErr := doc.ValidateNoExternalRefs(ctx)
				require.ErrorIs(t, valErr, references.ErrExternalRefNotAllowed)

				var joined interface{ Unwrap() []error }
				require.ErrorAs(t, valErr, &joined)
				unwrapped := joined.Unwrap()
				require.Len(t, unwrapped, len(tt.expectedRefs))
				for _, exp := range tt.expectedRefs {
					assert.Contains(t, valErr.Error(), exp.location)
					assert.Contains(t, valErr.Error(), string(exp.ref))
				}
			}
		})
	}
}

func TestOpenAPI_FindExternalRefs_NilAndCanceledContext(t *testing.T) {
	t.Parallel()

	var nilDoc *openapi.OpenAPI
	found, err := nilDoc.FindExternalRefs(context.Background())
	require.NoError(t, err)
	assert.Empty(t, found)
	require.NoError(t, nilDoc.ValidateNoExternalRefs(context.Background()))

	// Programmatically constructed documents with nil map values or zero-value JSONSchemas must not panic.
	serverVars := sequencedmap.New[string, *openapi.ServerVariable]()
	serverVars.Set("env", nil)
	schemas := sequencedmap.New[string, *oas3.JSONSchema[oas3.Referenceable]]()
	schemas.Set("Empty", &oas3.JSONSchema[oas3.Referenceable]{})
	programmaticDoc := &openapi.OpenAPI{
		Servers: []*openapi.Server{
			{URL: "https://api.example.com/{env}", Variables: serverVars},
		},
		Components: &openapi.Components{
			Schemas: schemas,
		},
	}
	found, err = programmaticDoc.FindExternalRefs(context.Background())
	require.NoError(t, err)
	assert.Empty(t, found)

	doc, _, err := openapi.Unmarshal(context.Background(), bytes.NewReader([]byte(`openapi: 3.0.3
info:
  title: Pet API
  version: 1.0.0
paths: {}
`)), openapi.WithSkipValidation())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	found, err = doc.FindExternalRefs(ctx)
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, found)

	err = doc.ValidateNoExternalRefs(ctx)
	require.ErrorIs(t, err, context.Canceled)
}
