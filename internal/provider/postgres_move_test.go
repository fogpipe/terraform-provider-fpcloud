package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestAManagedPostgresMovesOntoItsPostgresName(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		target  resource.ResourceWithMoveState
		source  string
		version int64
		prior   string
		want    map[string]string
	}{
		{"database", &PostgresResource{}, "fpcloud_database", 1,
			`{"id":"db-1","project":"shop","project_id":"p-1","name":"main","cpu":"500m"}`,
			map[string]string{"id": "db-1", "project": "shop", "project_id": "p-1", "name": "main", "cpu": "500m"}},
		{"database from version 0", &PostgresResource{}, "fpcloud_database", 0,
			`{"id":"db-1","project_id":"p-1","name":"main"}`,
			map[string]string{"id": "db-1", "project": "p-1", "project_id": "p-1"}},
		{"backup destination", &PostgresBackupDestinationResource{}, "fpcloud_database_backup_destination", 0,
			`{"id":"db-1","database_id":"db-1","bucket":"dumps"}`,
			map[string]string{"postgres_id": "db-1", "bucket": "dumps"}},
		{"instance", &PostgresResource{}, "fpcloud_instance", 0,
			`{"id":"db-1","project":"shop","project_id":"p-1","name":"main","database":"main","cpu":"500m"}`,
			map[string]string{"id": "db-1", "project": "shop", "project_id": "p-1", "name": "main", "database": "main", "cpu": "500m"}},
		{"instance backup destination", &PostgresBackupDestinationResource{}, "fpcloud_instance_backup_destination", 0,
			`{"id":"db-1","instance_id":"db-1","bucket":"dumps"}`,
			map[string]string{"postgres_id": "db-1", "bucket": "dumps"}},
		{"instance database", &PostgresDatabaseResource{}, "fpcloud_instance_database", 0,
			`{"id":"db-1/orders","instance_id":"db-1","name":"orders","owner":"orders"}`,
			map[string]string{"id": "db-1/orders", "postgres_id": "db-1", "name": "orders", "owner": "orders"}},
	} {
		var schemaResp resource.SchemaResponse
		tc.target.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		typ := schemaResp.Schema.Type().TerraformType(ctx)
		resp := resource.MoveStateResponse{TargetState: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(typ, nil)}}
		moved := false
		for _, mover := range tc.target.MoveState(ctx) {
			mover.StateMover(ctx, resource.MoveStateRequest{
				SourceTypeName:      tc.source,
				SourceSchemaVersion: tc.version,
				SourceRawState:      &tfprotov6.RawState{JSON: []byte(tc.prior)},
			}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("%s: %v", tc.name, resp.Diagnostics)
			}
			moved = moved || !resp.TargetState.Raw.IsNull()
		}
		if !moved {
			t.Fatalf("%s: no mover took %s", tc.name, tc.source)
		}
		var got map[string]tftypes.Value
		if err := resp.TargetState.Raw.As(&got); err != nil {
			t.Fatal(err)
		}
		for k, v := range tc.want {
			var s string
			if err := got[k].As(&s); err != nil || s != v {
				t.Errorf("%s: %s = %v, want %q", tc.name, k, got[k], v)
			}
		}
	}

	var other resource.MoveStateResponse
	for _, mover := range (&PostgresResource{}).MoveState(ctx) {
		mover.StateMover(ctx, resource.MoveStateRequest{SourceTypeName: "fpcloud_bucket", SourceRawState: &tfprotov6.RawState{JSON: []byte(`{"id":"b-1"}`)}}, &other)
	}
	if other.TargetState.Raw.Type() != nil && !other.TargetState.Raw.IsNull() {
		t.Error("a bucket's state was moved onto a Postgres instance")
	}
}
