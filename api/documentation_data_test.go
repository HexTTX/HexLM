/******************************************************************************
 *  File: api/documentation_data_test.go
 *  Description: Unit tests for documentation_data
 *
 *  Author: Devin Bell
 *  Email: DevinTTX@Gmail.com
 *  Created: 2026-08-27
 *
 *  Dependencies: none
 *
 *  Notes:
 *    - (see code for details)
 *
 *  (c) 2026 Devin Bell. All rights reserved.
 ******************************************************************************/

package api

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestEmbeddedAPIDocsRejectInvalidAssets(t *testing.T) {
	t.Run("missing shared metadata", func(t *testing.T) {
		assets := validDocumentationAssets()
		delete(assets, "docdata/shared.json")

		_, err := loadAPIDocsFromFS(assets)
		require.Error(t, err)
	})

	t.Run("malformed group", func(t *testing.T) {
		assets := validDocumentationAssets()
		assets["docdata/groups/example.json"] = &fstest.MapFile{Data: []byte("{")}

		_, err := loadAPIDocsFromFS(assets)
		require.Error(t, err)
	})

	t.Run("duplicate group id", func(t *testing.T) {
		assets := validDocumentationAssets()
		assets["docdata/manifest.json"] = &fstest.MapFile{Data: []byte(`{"version":1,"groups":[{"id":"example","path":"groups/example.json"},{"id":"example","path":"groups/duplicate.json"}]}`)}
		assets["docdata/groups/duplicate.json"] = assets["docdata/groups/example.json"]

		_, err := loadAPIDocsFromFS(assets)
		require.Error(t, err)
	})

	t.Run("duplicate endpoint", func(t *testing.T) {
		assets := validDocumentationAssets()
		assets["docdata/groups/example.json"] = &fstest.MapFile{Data: []byte(`{"id":"example","name":"Example","desc":"Example group","endpoints":[{"method":"GET","path":"/example","name":"Example endpoint","desc":"Example endpoint description","auth":false,"params":[],"response":"{}","response_schema":[{"name":"ok","type":"boolean","required":true,"desc":"Result","help":"Whether the request succeeded."}]},{"method":"GET","path":"/example","name":"Duplicate endpoint","desc":"Duplicate endpoint description","auth":false,"params":[],"response":"{}","response_schema":[{"name":"ok","type":"boolean","required":true,"desc":"Result","help":"Whether the request succeeded."}]}]}`)}

		_, err := loadAPIDocsFromFS(assets)
		require.Error(t, err)
	})

	t.Run("incomplete endpoint metadata", func(t *testing.T) {
		assets := validDocumentationAssets()
		assets["docdata/groups/example.json"] = &fstest.MapFile{Data: []byte(`{"id":"example","name":"Example","desc":"Example group","endpoints":[{"method":"GET","path":"/example","name":"Example endpoint","desc":"Example endpoint description","auth":false,"params":[],"response":"{}","response_schema":[]}]}`)}

		_, err := loadAPIDocsFromFS(assets)
		require.Error(t, err)
	})
}

func validDocumentationAssets() fstest.MapFS {
	return fstest.MapFS{
		"docdata/manifest.json":       &fstest.MapFile{Data: []byte(`{"version":1,"groups":[{"id":"example","path":"groups/example.json"}]}`)},
		"docdata/shared.json":         &fstest.MapFile{Data: []byte(`{"error_codes":[{"group":"General","range":"100-199","codes":[{"code":100,"message":"Success"}]}],"headers":[{"name":"Authorization","required":false,"desc":"Bearer token"}],"sign_algorithm":{"name":"Blake3","steps":["Hash the request."],"example":"hash(request)"}}`)},
		"docdata/groups/example.json": &fstest.MapFile{Data: []byte(`{"id":"example","name":"Example","desc":"Example group","endpoints":[{"method":"GET","path":"/example","name":"Example endpoint","desc":"Example endpoint description","auth":false,"params":[],"response":"{}","response_schema":[{"name":"ok","type":"boolean","required":true,"desc":"Result","help":"Whether the request succeeded."}]}]}`)},
	}
}
