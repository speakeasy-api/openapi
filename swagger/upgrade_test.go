package swagger

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/speakeasy-api/openapi/marshaller"
	"github.com/speakeasy-api/openapi/openapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpgrade_MinimalSwaggerJSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	inputSwaggerJSON := `{
  "swagger": "2.0",
  "info": {
    "title": "Minimal API",
    "version": "1.0.0"
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	// Unmarshal Swagger 2.0 (JSON)
	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(inputSwaggerJSON))
	require.NoError(t, err, "unmarshal should succeed")
	require.Empty(t, validationErrs, "swagger should be valid")

	// Upgrade to OpenAPI 3.0
	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err, "upgrade should succeed")
	require.NotNil(t, oaDoc, "openapi document should not be nil")

	// Marshal OpenAPI as JSON (match input format)
	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err, "marshal should succeed")

	actualJSON := buf.String()

	expectedJSON := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Minimal API",
    "version": "1.0.0"
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expectedJSON, actualJSON, "upgraded OpenAPI JSON should match expected")
}

func TestUpgrade_BodyParameter_To_RequestBody_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	inputSwaggerJSON := `{
  "swagger": "2.0",
  "info": {
    "title": "Body Param API",
    "version": "1.0.0"
  },
  "paths": {
    "/users": {
      "post": {
        "consumes": ["application/json"],
        "parameters": [
          {
            "in": "body",
            "name": "body",
            "required": true,
            "schema": {
              "type": "object",
              "properties": {
                "name": { "type": "string" }
              }
            }
          }
        ],
        "responses": {
          "201": {
            "description": "created"
          }
        }
      }
    }
  }
}
`

	// Unmarshal Swagger 2.0 (JSON)
	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(inputSwaggerJSON))
	require.NoError(t, err, "unmarshal should succeed")
	require.Empty(t, validationErrs, "swagger should be valid")

	// Upgrade to OpenAPI 3.0
	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err, "upgrade should succeed")
	require.NotNil(t, oaDoc, "openapi document should not be nil")

	// Preserve input format (JSON)
	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err, "marshal should succeed")

	actualJSON := buf.String()

	expectedJSON := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Body Param API",
    "version": "1.0.0"
  },
  "paths": {
    "/users": {
      "post": {
        "requestBody": {
          "content": {
            "application/json": {
              "schema": {
                "type": "object",
                "properties": {
                  "name": {
                    "type": "string"
                  }
                }
              }
            }
          },
          "required": true
        },
        "responses": {
          "201": {
            "description": "created"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expectedJSON, actualJSON, "upgraded OpenAPI JSON should map body parameter to requestBody")
}

func TestUpgrade_Servers_FromHostBasePathSchemes_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	inputSwaggerJSON := `{
  "swagger": "2.0",
  "info": {
    "title": "Server API",
    "version": "1.0.0"
  },
  "host": "api.example.com",
  "basePath": "/v1",
  "schemes": ["http", "https"],
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(inputSwaggerJSON))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Server API",
    "version": "1.0.0"
  },
  "servers": [
    {
      "url": "http://api.example.com/v1"
    },
    {
      "url": "https://api.example.com/v1"
    }
  ],
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "servers should be constructed from host/basePath/schemes")
}

func TestUpgrade_ResponseSchema_To_Content_WithProduces_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Produces API",
    "version": "1.0.0"
  },
  "produces": ["application/json", "application/xml"],
  "paths": {
    "/things": {
      "get": {
        "responses": {
          "200": {
            "description": "ok",
            "schema": { "type": "object" }
          }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Produces API",
    "version": "1.0.0"
  },
  "paths": {
    "/things": {
      "get": {
        "responses": {
          "200": {
            "description": "ok",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object"
                }
              },
              "application/xml": {
                "schema": {
                  "type": "object"
                }
              }
            }
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "response schema should be wrapped under content for each produces type")
}

func TestUpgrade_FormData_To_RequestBody_Multipart_File_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Upload API",
    "version": "1.0.0"
  },
  "paths": {
    "/upload": {
      "post": {
        "parameters": [
          { "in": "formData", "name": "file", "type": "file" },
          { "in": "formData", "name": "title", "type": "string", "required": true }
        ],
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Upload API",
    "version": "1.0.0"
  },
  "paths": {
    "/upload": {
      "post": {
        "requestBody": {
          "content": {
            "multipart/form-data": {
              "schema": {
                "type": "object",
                "properties": {
                  "file": {
                    "type": "string",
                    "format": "binary"
                  },
                  "title": {
                    "type": "string"
                  }
                }
              }
            }
          },
          "required": true
        },
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "formData with file should become multipart/form-data requestBody and set required=true if any field required")
}

func TestUpgrade_GlobalDefinitions_RefRewrite_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Defs API",
    "version": "1.0.0"
  },
  "definitions": {
    "MyModel": {
      "type": "object",
      "properties": {
        "id": { "type": "string" }
      }
    }
  },
  "paths": {
    "/x": {
      "get": {
        "produces": ["application/json"],
        "responses": {
          "200": {
            "description": "ok",
            "schema": { "$ref": "#/definitions/MyModel" }
          }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Defs API",
    "version": "1.0.0"
  },
  "paths": {
    "/x": {
      "get": {
        "responses": {
          "200": {
            "description": "ok",
            "content": {
              "application/json": {
                "schema": {
                  "$ref": "#/components/schemas/MyModel"
                }
              }
            }
          }
        }
      }
    }
  },
  "components": {
    "schemas": {
      "MyModel": {
        "type": "object",
        "properties": {
          "id": {
            "type": "string"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "definition refs should be rewritten to components.schemas and schemas moved under components")
}

func TestUpgrade_GlobalParameters_And_Responses_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Globals API",
    "version": "1.0.0"
  },
  "parameters": {
    "PageParam": { "name": "page", "in": "query", "type": "integer" },
    "BodyParam": {
      "name": "body",
      "in": "body",
      "schema": {
        "type": "object",
        "properties": {
          "n": { "type": "string" }
        }
      }
    }
  },
  "responses": {
    "NotFound": {
      "description": "not found",
      "schema": { "type": "string" },
      "headers": {
        "X-Rate-Limit": { "type": "integer", "format": "int32" }
      }
    }
  },
  "paths": {
    "/x": {
      "get": {
        "parameters": [
          { "$ref": "#/parameters/PageParam" },
          { "$ref": "#/parameters/BodyParam" }
        ],
        "responses": {
          "404": { "$ref": "#/responses/NotFound" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Globals API",
    "version": "1.0.0"
  },
  "paths": {
    "/x": {
      "get": {
        "parameters": [
          {
            "$ref": "#/components/parameters/PageParam"
          }
        ],
        "requestBody": {
          "$ref": "#/components/requestBodies/BodyParam"
        },
        "responses": {
          "404": {
            "$ref": "#/components/responses/NotFound"
          }
        }
      }
    }
  },
  "components": {
    "responses": {
      "NotFound": {
        "description": "not found",
        "headers": {
          "X-Rate-Limit": {
            "schema": {
              "type": "integer",
              "format": "int32"
            }
          }
        },
        "content": {
          "application/json": {
            "schema": {
              "type": "string"
            }
          }
        }
      }
    },
    "parameters": {
      "PageParam": {
        "name": "page",
        "in": "query",
        "schema": {
          "type": "integer"
        }
      }
    },
    "requestBodies": {
      "BodyParam": {
        "content": {
          "application/json": {
            "schema": {
              "type": "object",
              "properties": {
                "n": {
                  "type": "string"
                }
              }
            }
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "globals should map to components and references updated accordingly")
}

func TestUpgrade_Parameter_CollectionFormat_To_StyleExplode_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "CollectionFormat API",
    "version": "1.0.0"
  },
  "paths": {
    "/search": {
      "get": {
        "parameters": [
          {
            "name": "tags",
            "in": "query",
            "type": "array",
            "collectionFormat": "csv",
            "items": { "type": "string" }
          }
        ],
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "CollectionFormat API",
    "version": "1.0.0"
  },
  "paths": {
    "/search": {
      "get": {
        "parameters": [
          {
            "name": "tags",
            "in": "query",
            "style": "form",
            "explode": false,
            "schema": {
              "type": "array",
              "items": {
                "type": "string"
              }
            }
          }
        ],
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "collectionFormat csv should map to style=form, explode=false with array schema")
}

func TestUpgrade_SecurityDefinitions_To_SecuritySchemes_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Security API",
    "version": "1.0.0"
  },
  "securityDefinitions": {
    "basicAuth": {
      "type": "basic"
    },
    "apiKeyHeader": {
      "type": "apiKey",
      "name": "X-API-Key",
      "in": "header"
    },
    "oauth2Auth": {
      "type": "oauth2",
      "flow": "accessCode",
      "authorizationUrl": "https://auth.example.com/authorize",
      "tokenUrl": "https://auth.example.com/token",
      "scopes": {
        "read": "Read access",
        "write": "Write access"
      }
    }
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	// Note: Only asserting components.securitySchemes mapping and structure; path kept minimal
	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Security API",
    "version": "1.0.0"
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  },
  "components": {
    "securitySchemes": {
      "basicAuth": {
        "type": "http",
        "scheme": "basic"
      },
      "apiKeyHeader": {
        "type": "apiKey",
        "name": "X-API-Key",
        "in": "header"
      },
      "oauth2Auth": {
        "type": "oauth2",
        "flows": {
          "authorizationCode": {
            "authorizationUrl": "https://auth.example.com/authorize",
            "tokenUrl": "https://auth.example.com/token",
            "scopes": {
              "read": "Read access",
              "write": "Write access"
            }
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "securityDefinitions should map to components.securitySchemes with correct types/flows")
}

func TestUpgrade_Produces_Overrides_Global_YAML_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	// Global produces application/json, but operation overrides to text/plain
	inputYAML := `swagger: "2.0"
info:
  title: Produces Override
  version: "1.0.0"
produces:
  - application/json
paths:
  /data:
    get:
      produces:
        - text/plain
      responses:
        "200":
          description: ok
          schema:
            type: string
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(inputYAML))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	// Preserve YAML output
	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actualYAML := buf.String()

	expectedYAML := `openapi: 3.0.0
info:
  title: Produces Override
  version: 1.0.0
paths:
  /data:
    get:
      responses:
        "200":
          description: ok
          content:
            text/plain:
              schema:
                type: string
`

	require.Equal(t, expectedYAML, actualYAML, "operation-level produces should override global produces in response content")
}

func TestUpgrade_FormData_UrlEncoded_YAML_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	// formData without file -> application/x-www-form-urlencoded and aggregate fields
	inputYAML := `swagger: "2.0"
info:
  title: Submit API
  version: "1.0.0"
paths:
  /submit:
    post:
      parameters:
        - in: formData
          name: a
          type: string
          required: true
        - in: formData
          name: b
          type: integer
      responses:
        "200":
          description: ok
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(inputYAML))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actualYAML := buf.String()

	expectedYAML := `openapi: 3.0.0
info:
  title: Submit API
  version: 1.0.0
paths:
  /submit:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                a:
                  type: string
                b:
                  type: integer
        required: true
      responses:
        "200":
          description: ok
`

	require.Equal(t, expectedYAML, actualYAML, "formData without file should map to x-www-form-urlencoded and aggregate fields in object schema")
}

func TestUpgrade_Response_Examples_To_Content_Example_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Examples API",
    "version": "1.0.0"
  },
  "paths": {
    "/ex": {
      "get": {
        "produces": ["application/json"],
        "responses": {
          "200": {
            "description": "ok",
            "schema": { "type": "object", "properties": { "id": { "type": "integer" } } },
            "examples": {
              "application/json": { "id": 123 }
            }
          }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Examples API",
    "version": "1.0.0"
  },
  "paths": {
    "/ex": {
      "get": {
        "responses": {
          "200": {
            "description": "ok",
            "content": {
              "application/json": {
                "schema": {
                  "type": "object",
                  "properties": {
                    "id": {
                      "type": "integer"
                    }
                  }
                },
                "example": {"id": 123}
              }
            }
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "response examples should map to content[mediaType].example")
}

func TestUpgrade_Info_Contact_License_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": {
    "title": "Info API",
    "description": "API with contact and license",
    "termsOfService": "https://example.com/tos",
    "contact": {
      "name": "Alice",
      "url": "https://example.com",
      "email": "alice@example.com"
    },
    "license": {
      "name": "MIT",
      "url": "https://opensource.org/licenses/MIT"
    },
    "version": "1.0.0"
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Info API",
    "version": "1.0.0",
    "description": "API with contact and license",
    "termsOfService": "https://example.com/tos",
    "contact": {
      "name": "Alice",
      "url": "https://example.com",
      "email": "alice@example.com"
    },
    "license": {
      "name": "MIT",
      "url": "https://opensource.org/licenses/MIT"
    }
  },
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "info.contact/license/termsOfService should be preserved")
}

func TestUpgrade_Tags_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": { "title": "Tags API", "version": "1.0.0" },
  "tags": [
    { "name": "users", "description": "User operations" },
    { "name": "admin", "description": "Admin operations" }
  ],
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Tags API",
    "version": "1.0.0"
  },
  "tags": [
    {
      "name": "users",
      "description": "User operations"
    },
    {
      "name": "admin",
      "description": "Admin operations"
    }
  ],
  "paths": {
    "/ping": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "root tags should be preserved")
}

func TestUpgrade_SecurityDefinitions_AllOAuthFlows_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": { "title": "OAuth Flows API", "version": "1.0.0" },
  "securityDefinitions": {
    "implicitFlow": {
      "type": "oauth2",
      "flow": "implicit",
      "authorizationUrl": "https://auth.example.com/authorize",
      "scopes": { "read": "Read access" }
    },
    "passwordFlow": {
      "type": "oauth2",
      "flow": "password",
      "tokenUrl": "https://auth.example.com/token",
      "scopes": { "write": "Write access" }
    },
    "applicationFlow": {
      "type": "oauth2",
      "flow": "application",
      "tokenUrl": "https://auth.example.com/token",
      "scopes": { "svc": "Service access" }
    },
    "accessCodeFlow": {
      "type": "oauth2",
      "flow": "accessCode",
      "authorizationUrl": "https://auth.example.com/authorize",
      "tokenUrl": "https://auth.example.com/token",
      "scopes": { "all": "All access" }
    }
  },
  "paths": {
    "/ok": {
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "OAuth Flows API",
    "version": "1.0.0"
  },
  "paths": {
    "/ok": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  },
  "components": {
    "securitySchemes": {
      "implicitFlow": {
        "type": "oauth2",
        "flows": {
          "implicit": {
            "authorizationUrl": "https://auth.example.com/authorize",
            "scopes": {
              "read": "Read access"
            }
          }
        }
      },
      "passwordFlow": {
        "type": "oauth2",
        "flows": {
          "password": {
            "tokenUrl": "https://auth.example.com/token",
            "scopes": {
              "write": "Write access"
            }
          }
        }
      },
      "applicationFlow": {
        "type": "oauth2",
        "flows": {
          "clientCredentials": {
            "tokenUrl": "https://auth.example.com/token",
            "scopes": {
              "svc": "Service access"
            }
          }
        }
      },
      "accessCodeFlow": {
        "type": "oauth2",
        "flows": {
          "authorizationCode": {
            "authorizationUrl": "https://auth.example.com/authorize",
            "tokenUrl": "https://auth.example.com/token",
            "scopes": {
              "all": "All access"
            }
          }
        }
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "all OAuth2 flows should map to OAS3 flows")
}

func TestUpgrade_GlobalSecurityRequirements_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": { "title": "SecurityReq API", "version": "1.0.0" },
  "securityDefinitions": {
    "apiKeyHeader": {
      "type": "apiKey",
      "name": "X-API-Key",
      "in": "header"
    }
  },
  "security": [
    { "apiKeyHeader": [] }
  ],
  "paths": {
    "/ok": {
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "SecurityReq API",
    "version": "1.0.0"
  },
  "security": [
    {
      "apiKeyHeader": []
    }
  ],
  "paths": {
    "/ok": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      }
    }
  },
  "components": {
    "securitySchemes": {
      "apiKeyHeader": {
        "type": "apiKey",
        "name": "X-API-Key",
        "in": "header"
      }
    }
  }
}
`

	require.Equal(t, expected, actual, "global security requirements should be preserved")
}

func TestUpgrade_PathLevelParameters_JSON_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	input := `{
  "swagger": "2.0",
  "info": { "title": "Path Params API", "version": "1.0.0" },
  "paths": {
    "/users/{id}": {
      "parameters": [
        { "name": "id", "in": "path", "required": true, "type": "string" },
        { "name": "version", "in": "query", "type": "integer" }
      ],
      "get": {
        "responses": {
          "200": { "description": "ok" }
        }
      }
    }
  }
}
`

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err)
	require.Empty(t, validationErrs)

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err)
	require.NotNil(t, oaDoc)

	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err)

	actual := buf.String()

	expected := `{
  "openapi": "3.0.0",
  "info": {
    "title": "Path Params API",
    "version": "1.0.0"
  },
  "paths": {
    "/users/{id}": {
      "get": {
        "responses": {
          "200": {
            "description": "ok"
          }
        }
      },
      "parameters": [
        {
          "name": "id",
          "in": "path",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "version",
          "in": "query",
          "schema": {
            "type": "integer"
          }
        }
      ]
    }
  }
}
`

	require.Equal(t, expected, actual, "path-level non-body parameters should be preserved and mapped with schema")
}

func TestUpgrade_PreservesSemantics_Success(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name: "empty operation security removes global security",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
securityDefinitions:
  key: {type: apiKey, name: X-Key, in: header}
security:
  - key: []
paths:
  /health:
    get:
      security: []
      responses: {"200": {description: ok}}
  /private:
    get:
      responses: {"200": {description: ok}}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
security:
  - key: []
paths:
  /health:
    get:
      security: []
      responses:
        "200":
          description: ok
  /private:
    get:
      responses:
        "200":
          description: ok
components:
  securitySchemes:
    key:
      type: apiKey
      name: X-Key
      in: header
`,
		},
		{
			name: "basePath without host becomes a relative server",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
basePath: /api/v1
schemes: [https]
paths: {}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
servers:
  - url: /api/v1
paths: {}
`,
		},
		{
			name: "root basePath without host relies on the default server",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
basePath: /
paths: {}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
paths: {}
`,
		},
		{
			name: "path-level formData becomes a requestBody on each operation",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
parameters:
  Token: {name: token, in: formData, type: string}
paths:
  /login:
    parameters:
      - {name: password, in: formData, required: true, type: string}
      - {$ref: "#/parameters/Token"}
      - {name: trace, in: query, type: string}
    post:
      consumes: [application/x-www-form-urlencoded]
      responses: {"200": {description: ok}}
    put:
      consumes: [application/x-www-form-urlencoded]
      parameters:
        - {name: token, in: formData, type: integer}
      responses: {"200": {description: ok}}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
paths:
  /login:
    post:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                password:
                  type: string
                token:
                  type: string
        required: true
      responses:
        "200":
          description: ok
    put:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                password:
                  type: string
                token:
                  type: integer
        required: true
      responses:
        "200":
          description: ok
    parameters:
      - name: trace
        in: query
        schema:
          type: string
`,
		},
		{
			name: "path-level body becomes a requestBody unless the operation declares its own payload",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
parameters:
  Shared: {name: body, in: body, schema: {type: object}}
paths:
  /inline:
    parameters:
      - {name: body, in: body, required: true, schema: {type: string}}
    post:
      responses: {"200": {description: ok}}
  /ref:
    parameters:
      - {$ref: "#/parameters/Shared"}
    post:
      responses: {"200": {description: ok}}
    put:
      parameters:
        - {name: body, in: body, schema: {type: integer}}
      responses: {"200": {description: ok}}
    patch:
      consumes: [application/x-www-form-urlencoded]
      parameters:
        - {name: field, in: formData, type: string}
      responses: {"200": {description: ok}}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
paths:
  /inline:
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: string
        required: true
      responses:
        "200":
          description: ok
  /ref:
    post:
      requestBody:
        $ref: '#/components/requestBodies/Shared'
      responses:
        "200":
          description: ok
    put:
      requestBody:
        content:
          application/json:
            schema:
              type: integer
      responses:
        "200":
          description: ok
    patch:
      requestBody:
        content:
          application/x-www-form-urlencoded:
            schema:
              type: object
              properties:
                field:
                  type: string
        required: false
      responses:
        "200":
          description: ok
components:
  requestBodies:
    Shared:
      content:
        application/json:
          schema:
            type: object
`,
		},
		{
			name: "shared body is inlined when the operation overrides consumes",
			input: `swagger: "2.0"
info: {title: t, version: "1"}
consumes: [text/plain]
parameters:
  Shared: {name: body, in: body, required: true, schema: {type: object}}
  Trace: {name: trace, in: query, type: string}
paths:
  /x:
    parameters:
      - {$ref: "#/parameters/Shared"}
      - {$ref: "#/parameters/Trace"}
    post:
      consumes: [application/xml]
      responses: {"200": {description: ok}}
    put:
      consumes: [text/plain]
      responses: {"200": {description: ok}}
`,
			expected: `openapi: 3.0.0
info:
  title: t
  version: "1"
paths:
  /x:
    post:
      requestBody:
        content:
          application/xml:
            schema:
              type: object
        required: true
      responses:
        "200":
          description: ok
    put:
      requestBody:
        $ref: '#/components/requestBodies/Shared'
      responses:
        "200":
          description: ok
    parameters:
      - $ref: '#/components/parameters/Trace'
components:
  parameters:
    Trace:
      name: trace
      in: query
      schema:
        type: string
  requestBodies:
    Shared:
      content:
        text/plain:
          schema:
            type: object
      required: true
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, upgradeYAML(t, tt.input), "upgraded document should keep the API's meaning")
		})
	}
}

func TestUpgrade_ArrayParameterStyle_Success(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		in              string
		format          string
		expectedStyle   openapi.SerializationStyle
		expectedExplode bool
	}{
		{name: "query default", in: "query", format: "", expectedStyle: openapi.SerializationStyleForm, expectedExplode: false},
		{name: "query csv", in: "query", format: "collectionFormat: csv", expectedStyle: openapi.SerializationStyleForm, expectedExplode: false},
		{name: "query multi", in: "query", format: "collectionFormat: multi", expectedStyle: openapi.SerializationStyleForm, expectedExplode: true},
		{name: "query ssv", in: "query", format: "collectionFormat: ssv", expectedStyle: openapi.SerializationStyleSpaceDelimited, expectedExplode: false},
		{name: "query pipes", in: "query", format: "collectionFormat: pipes", expectedStyle: openapi.SerializationStylePipeDelimited, expectedExplode: false},
		{name: "path default", in: "path", format: "", expectedStyle: openapi.SerializationStyleSimple, expectedExplode: false},
		{name: "path csv", in: "path", format: "collectionFormat: csv", expectedStyle: openapi.SerializationStyleSimple, expectedExplode: false},
		{name: "path pipes", in: "path", format: "collectionFormat: pipes", expectedStyle: openapi.SerializationStyleSimple, expectedExplode: false},
		{name: "header default", in: "header", format: "", expectedStyle: openapi.SerializationStyleSimple, expectedExplode: false},
		{name: "header csv", in: "header", format: "collectionFormat: csv", expectedStyle: openapi.SerializationStyleSimple, expectedExplode: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			actual := upgradeYAML(t, `swagger: "2.0"
info: {title: t, version: "1"}
paths:
  /items/{ids}:
    get:
      parameters:
        - name: ids
          in: `+tt.in+`
          required: true
          type: array
          items: {type: string}
          `+tt.format+`
      responses: {"200": {description: ok}}
`)

			expected := `openapi: 3.0.0
info:
  title: t
  version: "1"
paths:
  /items/{ids}:
    get:
      parameters:
        - name: ids
          in: ` + tt.in + `
          required: true
          style: ` + string(tt.expectedStyle) + `
          explode: ` + strconv.FormatBool(tt.expectedExplode) + `
          schema:
            type: array
            items:
              type: string
      responses:
        "200":
          description: ok
`
			assert.Equal(t, expected, actual, "array parameter should keep its serialization")
		})
	}
}

// upgradeYAML upgrades a Swagger 2.0 YAML document, checks the result is valid OpenAPI and returns it as YAML.
func upgradeYAML(t *testing.T, input string) string {
	t.Helper()
	ctx := t.Context()

	swDoc, validationErrs, err := Unmarshal(ctx, strings.NewReader(input))
	require.NoError(t, err, "unmarshal should succeed")
	require.Empty(t, validationErrs, "swagger should be valid")

	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err, "upgrade should succeed")
	require.NotNil(t, oaDoc, "openapi document should not be nil")
	oaDoc.GetCore().SetConfig(swDoc.GetCore().GetConfig())

	var buf bytes.Buffer
	require.NoError(t, marshaller.Marshal(ctx, oaDoc, &buf), "marshal should succeed")
	output := buf.String()

	_, validationErrs, err = openapi.Unmarshal(ctx, strings.NewReader(output))
	require.NoError(t, err, "upgraded document should unmarshal")
	require.Empty(t, validationErrs, "upgraded document should be valid")

	return output
}

func TestUpgrade_Petstore_YAML_Success(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	// Read the petstore swagger file
	inputBytes, err := os.ReadFile("testdata/petstore.swagger.yaml")
	require.NoError(t, err, "should read petstore swagger file")

	// Unmarshal Swagger 2.0
	swDoc, validationErrs, err := Unmarshal(ctx, bytes.NewReader(inputBytes))
	require.NoError(t, err, "unmarshal should succeed")
	require.Empty(t, validationErrs, "swagger should be valid")

	// Upgrade to OpenAPI 3.0
	oaDoc, err := Upgrade(ctx, swDoc)
	require.NoError(t, err, "upgrade should succeed")
	require.NotNil(t, oaDoc, "openapi document should not be nil")

	// Preserve YAML format
	cfg := swDoc.GetCore().GetConfig()
	oaDoc.GetCore().SetConfig(cfg)

	// Marshal the upgraded document
	var buf bytes.Buffer
	err = marshaller.Marshal(ctx, oaDoc, &buf)
	require.NoError(t, err, "marshal should succeed")

	actualYAML := buf.String()

	// Read the expected output
	expectedBytes, err := os.ReadFile("testdata/petstore.expected.openapi.yaml")
	require.NoError(t, err, "should read expected openapi file")
	expectedYAML := string(expectedBytes)

	require.Equal(t, expectedYAML, actualYAML, "upgraded petstore should match expected OpenAPI output")
}
