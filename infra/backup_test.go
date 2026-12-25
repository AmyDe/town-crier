package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

type recordedResource struct {
	typ    string
	name   string
	inputs resource.PropertyMap
}

type recordingMocks struct {
	mu        sync.Mutex
	resources []recordedResource
}

func (m *recordingMocks) NewResource(args pulumi.MockResourceArgs) (string, resource.PropertyMap, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resources = append(m.resources, recordedResource{typ: args.TypeToken, name: args.Name, inputs: args.Inputs})
	outputs := args.Inputs.Copy()
	id := args.Name + "-id"
	if args.TypeToken == "azure-native:storage:StorageAccount" {
		id = "/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/" + args.Name
	}
	if args.TypeToken == "azure-native:cognitiveservices:Account" {
		id = "/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.CognitiveServices/accounts/" + args.Name
	}
	if args.TypeToken == "azure-native:containerregistry:Registry" {
		id = "/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.ContainerRegistry/registries/" + args.Name
	}
	if args.TypeToken == "azure-native:applicationinsights:Component" {
		id = "/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.Insights/components/" + args.Name
	}
	return id, outputs, nil
}

func (m *recordingMocks) Call(args pulumi.MockCallArgs) (resource.PropertyMap, error) {
	return args.Args, nil
}

func (m *recordingMocks) byType(typ string) []recordedResource {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []recordedResource
	for _, r := range m.resources {
		if strings.EqualFold(r.typ, typ) {
			out = append(out, r)
		}
	}
	return out
}

func runWithMocks(t *testing.T, fn func(ctx *pulumi.Context) error, opts ...pulumi.RunOption) *recordingMocks {
	t.Helper()
	mocks := &recordingMocks{}
	if err := pulumi.RunErr(fn, append(opts, pulumi.WithMocks("town-crier", "test", mocks))...); err != nil {
		t.Fatal(err)
	}
	return mocks
}

func prop(t *testing.T, pm resource.PropertyMap, key string) resource.PropertyValue {
	t.Helper()
	v, ok := pm[resource.PropertyKey(key)]
	if !ok {
		t.Fatalf("property %q missing from %v", key, pm)
	}
	return v
}

func TestBackupStorageAccountName_FitsStorageAccountRules(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"dev", "prod"} {
		name := BackupStorageAccountName(env)
		if len(name) < 3 || len(name) > 24 || strings.ToLower(name) != name || strings.ContainsAny(name, "-_") {
			t.Errorf("%q is not a valid storage account name", name)
		}
		if name == StorageAccountName(env) {
			t.Errorf("backup account must differ from the share-cards account")
		}
	}
}

func TestCreateBackupStorage_AccountIsHardenedAndCool(t *testing.T) {
	t.Parallel()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createBackupStorage(ctx, "dev", pulumi.String("rg").ToStringOutput(), pulumi.String("principal-1").ToStringOutput(), nil)
	})

	accounts := mocks.byType("azure-native:storage:StorageAccount")
	if len(accounts) != 1 {
		t.Fatalf("got %d storage accounts, want 1", len(accounts))
	}
	in := accounts[0].inputs
	checks := map[string]any{
		"accountName":            "sttcbackupdev",
		"accessTier":             "Cool",
		"kind":                   "StorageV2",
		"allowBlobPublicAccess":  false,
		"allowSharedKeyAccess":   false,
		"enableHttpsTrafficOnly": true,
		"minimumTlsVersion":      "TLS1_2",
	}
	for k, want := range checks {
		got := prop(t, in, k).V
		if got != want {
			t.Errorf("%s = %v, want %v", k, got, want)
		}
	}
	if sku := prop(t, in, "sku").ObjectValue()["name"].V; sku != "Standard_LRS" {
		t.Errorf("sku = %v, want Standard_LRS", sku)
	}

	containers := mocks.byType("azure-native:storage:BlobContainer")
	if len(containers) != 1 {
		t.Fatalf("got %d containers, want 1", len(containers))
	}
	if got := prop(t, containers[0].inputs, "containerName").V; got != "pg-backups" {
		t.Errorf("container = %v, want pg-backups", got)
	}
	if got := prop(t, containers[0].inputs, "publicAccess").V; got != "None" {
		t.Errorf("publicAccess = %v, want None", got)
	}
}

func TestCreateBackupStorage_LifecycleDeletesBlockBlobsAfter30Days(t *testing.T) {
	t.Parallel()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createBackupStorage(ctx, "prod", pulumi.String("rg").ToStringOutput(), pulumi.String("principal-1").ToStringOutput(), nil)
	})

	policies := mocks.byType("azure-native:storage:ManagementPolicy")
	if len(policies) != 1 {
		t.Fatalf("got %d management policies, want 1", len(policies))
	}
	rules := prop(t, policies[0].inputs, "policy").ObjectValue()["rules"].ArrayValue()
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1", len(rules))
	}
	rule := rules[0].ObjectValue()
	if rule["enabled"].V != true || rule["type"].V != "Lifecycle" {
		t.Errorf("rule must be an enabled Lifecycle rule: %v", rule)
	}
	def := rule["definition"].ObjectValue()
	blobTypes := def["filters"].ObjectValue()["blobTypes"].ArrayValue()
	if len(blobTypes) != 1 || blobTypes[0].V != "blockBlob" {
		t.Errorf("blobTypes = %v, want [blockBlob]", blobTypes)
	}
	del := def["actions"].ObjectValue()["baseBlob"].ObjectValue()["delete"].ObjectValue()
	if got := del["daysAfterCreationGreaterThan"].V; got != float64(30) {
		t.Errorf("daysAfterCreationGreaterThan = %v, want 30", got)
	}
}

func TestCreateBackupStorage_OnlyBackupIdentityHasDataRole(t *testing.T) {
	t.Parallel()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createBackupStorage(ctx, "dev", pulumi.String("rg").ToStringOutput(), pulumi.String("backup-principal").ToStringOutput(), nil)
	})

	roles := mocks.byType("azure-native:authorization:RoleAssignment")
	if len(roles) != 1 {
		t.Fatalf("got %d role assignments, want 1", len(roles))
	}
	in := roles[0].inputs
	if got := prop(t, in, "principalId").V; got != "backup-principal" {
		t.Errorf("principalId = %v, want the backup identity", got)
	}
	if got := prop(t, in, "roleDefinitionId").V.(string); !strings.HasSuffix(got, storageBlobDataContributorRoleID) {
		t.Errorf("roleDefinitionId = %q, want Storage Blob Data Contributor", got)
	}
	if got := prop(t, in, "scope").V.(string); !strings.HasSuffix(got, "/storageAccounts/sttcbackupdev") {
		t.Errorf("scope = %q, want the backup account", got)
	}
}

func backupTestContext() envContext {
	return envContext{
		env:                         "dev",
		resourceGroupName:           pulumi.String("rg").ToStringOutput(),
		environmentID:               pulumi.String("env-id").ToStringOutput(),
		acrLoginServer:              pulumi.String("acr.example").ToStringOutput(),
		acrPullIdentityID:           pulumi.String("acr-pull-id").ToStringOutput(),
		cosmosDataIdentityID:        pulumi.String("api-identity-id").ToStringOutput(),
		cosmosDataIdentityClientID:  pulumi.String("api-client-id").ToStringOutput(),
		backupIdentityID:            pulumi.String("backup-identity-id").ToStringOutput(),
		backupIdentityClientID:      pulumi.String("backup-client-id").ToStringOutput(),
		postgresServerFqdn:          pulumi.String("pg.example").ToStringOutput(),
		appInsightsConnectionString: pulumi.String("ai").ToStringOutput(),
		acsConnectionString:         pulumi.String("acs").ToStringOutput(),
		apnsAuthKey:                 pulumi.String("apns").ToStringOutput(),
		fcmServiceAccountJSON:       pulumi.String("fcm").ToStringOutput(),
		auth0M2mClientID:            pulumi.String("a0id").ToStringOutput(),
		auth0M2mClientSecret:        pulumi.String("a0secret").ToStringOutput(),
	}
}

func backupJobInputs(t *testing.T) resource.PropertyMap {
	t.Helper()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createWorkerJob(ctx, backupTestContext(), "pg-backup", "15 5 * * *", 600, "pg-backup")
	})
	jobs := mocks.byType("azure-native:app:Job")
	if len(jobs) != 1 {
		t.Fatalf("got %d jobs, want 1", len(jobs))
	}
	if jobs[0].name != "job-tc-pg-backup-dev" {
		t.Errorf("job name = %q", jobs[0].name)
	}
	return jobs[0].inputs
}

func TestBackupJob_ScheduleAndTimeout(t *testing.T) {
	t.Parallel()
	cfg := prop(t, backupJobInputs(t), "configuration").ObjectValue()
	if got := cfg["replicaTimeout"].V; got != float64(600) {
		t.Errorf("replicaTimeout = %v, want 600", got)
	}
	if got := cfg["triggerType"].V; got != "Schedule" {
		t.Errorf("triggerType = %v, want Schedule", got)
	}
	sched := cfg["scheduleTriggerConfig"].ObjectValue()
	if got := sched["cronExpression"].V; got != "15 5 * * *" {
		t.Errorf("cron = %v", got)
	}
	if sched["parallelism"].V != float64(1) || sched["replicaCompletionCount"].V != float64(1) {
		t.Errorf("parallelism and completion count must be 1: %v", sched)
	}
	if got, ok := cfg["replicaRetryLimit"]; !ok || got.V != float64(0) {
		t.Errorf("replicaRetryLimit = %v, want 0", got)
	}
}

func TestBackupJob_RunsAsBackupIdentityOnly(t *testing.T) {
	t.Parallel()
	in := backupJobInputs(t)
	ids := prop(t, in, "identity").ObjectValue()["userAssignedIdentities"].ArrayValue()
	var got []string
	for _, v := range ids {
		got = append(got, v.V.(string))
	}
	want := map[string]bool{"acr-pull-id": true, "backup-identity-id": true}
	if len(got) != len(want) {
		t.Fatalf("identities = %v, want acr pull and backup only", got)
	}
	for _, g := range got {
		if !want[g] {
			t.Errorf("unexpected identity %q", g)
		}
	}
}

func TestBackupJob_EnvAndNoApplicationSecrets(t *testing.T) {
	t.Parallel()
	in := backupJobInputs(t)

	env := map[string]resource.PropertyValue{}
	var envNames []string
	containers := prop(t, in, "template").ObjectValue()["containers"].ArrayValue()
	for _, e := range containers[0].ObjectValue()["env"].ArrayValue() {
		o := e.ObjectValue()
		name := o["name"].V.(string)
		env[name] = o["value"]
		envNames = append(envNames, name)
		if _, ok := o["secretRef"]; ok {
			t.Errorf("env %s must not reference a secret", name)
		}
	}
	want := map[string]string{
		"WORKER_MODE":      "pg-backup",
		"AZURE_CLIENT_ID":  "backup-client-id",
		"POSTGRES_USER":    "towncrier_backup_reader",
		"POSTGRES_HOST":    "pg.example",
		"POSTGRES_DB":      "town_crier_dev",
		"BACKUP_BLOB_URL":  "https://sttcbackupdev.blob.core.windows.net/",
		"BACKUP_CONTAINER": "pg-backups",
	}
	for k, v := range want {
		got, ok := env[k]
		if !ok || got.V != v {
			t.Errorf("%s = %v, want %q", k, got, v)
		}
	}
	for _, name := range envNames {
		for _, banned := range []string{"ACS_", "APNS_", "FCM_", "AUTH0_"} {
			if strings.HasPrefix(name, banned) {
				t.Errorf("backup job must not carry %s", name)
			}
		}
	}

	cfg := prop(t, in, "configuration").ObjectValue()
	if secrets, ok := cfg["secrets"]; ok && secrets.IsArray() && len(secrets.ArrayValue()) != 0 {
		t.Errorf("backup job must carry no secrets, got %v", secrets)
	}
}

func TestWorkerJob_OtherModesLeaveRetryLimitUnset(t *testing.T) {
	t.Parallel()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createWorkerJob(ctx, backupTestContext(), "pg-purge", "0 2 * * *", 600, "pg-purge")
	})
	cfg := prop(t, mocks.byType("azure-native:app:Job")[0].inputs, "configuration").ObjectValue()
	if _, ok := cfg["replicaRetryLimit"]; ok {
		t.Errorf("only pg-backup sets replicaRetryLimit")
	}
}

func TestWorkerJob_OtherModesKeepAPIIdentity(t *testing.T) {
	t.Parallel()
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return createWorkerJob(ctx, backupTestContext(), "pg-purge", "0 2 * * *", 600, "pg-purge")
	})
	in := mocks.byType("azure-native:app:Job")[0].inputs
	ids := prop(t, in, "identity").ObjectValue()["userAssignedIdentities"].ArrayValue()
	found := false
	for _, v := range ids {
		if v.V == "api-identity-id" {
			found = true
		}
		if v.V == "backup-identity-id" {
			t.Errorf("non-backup job must not use the backup identity")
		}
	}
	if !found {
		t.Errorf("pg-purge must keep the API data identity")
	}
}
