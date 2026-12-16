package provider

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/ini.v1"
)

const testErrorMessage = "Unexpected result for "

func TestAwsArgs(t *testing.T) {
	const testRegion = "eu-west-1"
	const testRegionFlag = "--region"
	const testGetTokenFlag = "get-token"
	const testClusterArn = "arn:aws:eks:eu-west-1:123456789:cluster/testCluster"
	const testClusterNameFlag = "--cluster-name"
	const testClusterName = "testCluster"
	// the testcase should have the CommandOptions struct, the region string, the clustername string and the arn string and expected array
	testCases := []struct {
		name        string
		Command     CommandOptions
		region      string
		clusterName string
		arn         string
		expected    []string
	}{
		{
			name:        "Test_AwsArgs_only_role",
			Command:     CommandOptions{AwsRoleString: "testRole", AwsAuth: false},
			region:      testRegion,
			clusterName: testClusterName,
			arn:         testClusterArn,
			expected:    []string{testRegionFlag, testRegion, "eks", testGetTokenFlag, testClusterNameFlag, testClusterName, "--role-arn", "arn:aws:iam::123456789:role/testRole"},
		},
		{
			name:        "Test_AwsArgs_only_role_with_aws_auth",
			Command:     CommandOptions{AwsRoleString: "testRole", AwsAuth: true},
			region:      testRegion,
			clusterName: testClusterName,
			arn:         testClusterArn,
			expected:    []string{"token", "-i", testClusterName, "--role-arn", "arn:aws:iam::123456789:role/testRole"},
		},
		{
			name:        "Test_AwsArgs_without_role",
			Command:     CommandOptions{AwsRoleString: "", AwsAuth: false},
			region:      testRegion,
			clusterName: testClusterName,
			arn:         testClusterArn,
			expected:    []string{testRegionFlag, testRegion, "eks", testGetTokenFlag, testClusterNameFlag, testClusterName},
		},
		{
			name:        "Test_AwsArgs_without_role_with_aws_auth",
			Command:     CommandOptions{AwsRoleString: "", AwsAuth: true},
			region:      testRegion,
			clusterName: testClusterName,
			arn:         testClusterArn,
			expected:    []string{testRegionFlag, testRegion, "eks", testGetTokenFlag, testClusterNameFlag, testClusterName},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var c CommandOptions = CommandOptions{AwsRoleString: tc.Command.AwsRoleString, AwsAuth: tc.Command.AwsAuth}
			args := c.AwsArgs(tc.region, tc.clusterName, tc.arn)
			assert.Equal(t, tc.expected, args, testErrorMessage+tc.name)
		})
	}
}

func TestSetClusterName(t *testing.T) {
	testCases := []struct {
		name           string
		AwsClusterName bool
		ClusterName    string
		expected       string
	}{
		{
			name:           "Full_Cluster_output",
			AwsClusterName: false,
			ClusterName:    "arn:aws:eks:ap-southeast-2:234432434234:cluster/testCLuster01",
			expected:       "234432434234:ap-southeast-2:testCLuster01",
		},
		{
			name:           "Short_ARN_output",
			AwsClusterName: true,
			ClusterName:    "arn:aws:eks:ap-southeast-2:234432434234:cluster/testCLuster02",
			expected:       "ap-southeast-2:testCLuster02",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			c := CommandOptions{AwsClusterName: tc.AwsClusterName}
			result := c.SetClusterName(&tc.ClusterName)
			assert.Equal(t, tc.expected, result, testErrorMessage+tc.name)
		})
	}
}

func TestRemoveString(t *testing.T) {
	testCases := []struct {
		name         string
		fullString   string
		whatToRemove string
		expected     string
	}{
		{
			name:         "Test_proifle_remove",
			fullString:   "profile test",
			whatToRemove: "profile",
			expected:     "test",
		}, {
			name:         "Test_default_without_profile",
			fullString:   "default",
			whatToRemove: "profile",
			expected:     "default",
		}, {
			name:         "Test_temp_profile_name_with_profile_word",
			fullString:   "temp-profile",
			whatToRemove: "profile",
			expected:     "temp-profile",
		}, {
			name:         "Test_profile_word_only",
			fullString:   "profile",
			whatToRemove: "profile",
			expected:     "profile",
		}, {
			name:         "Test_config_profile_with_profile_in_name",
			fullString:   "profile my-profile",
			whatToRemove: "profile",
			expected:     "my-profile",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := removeString(tc.whatToRemove, tc.fullString)
			assert.Equal(t, tc.expected, result, testErrorMessage+tc.name)
		})
	}
}

func TestCheckIfItsAssumeRole(t *testing.T) {
	t.Run("AssumeRole_without_session_token", func(t *testing.T) {
		cfg, err := ini.Load([]byte("[profile role]\nrole_arn = arn:aws:iam::123456789012:role/MyRole\nsource_profile = default\n"))
		require.NoError(t, err)
		isRole, arn := checkIfItsAssumeRole(cfg.Section("profile role").Keys())
		assert.True(t, isRole)
		assert.Equal(t, "arn:aws:iam::123456789012:role/MyRole", arn)
	})

	t.Run("TempSession_with_role_arn_metadata_is_not_assume_role", func(t *testing.T) {
		cfg, err := ini.Load([]byte("[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\naws_session_token = token123\nrole_arn = arn:aws:iam::123456789012:role/MyRole\n"))
		require.NoError(t, err)
		isRole, arn := checkIfItsAssumeRole(cfg.Section("temp").Keys())
		assert.False(t, isRole)
		assert.Empty(t, arn)
	})
}

func TestValidateProfileSection(t *testing.T) {
	future := time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339)
	past := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)

	testCases := []struct {
		name        string
		sectionName string
		iniData     string
		expectErr   bool
	}{
		{
			name:        "Valid_long_term_credentials",
			sectionName: "default",
			iniData:     "[default]\naws_access_key_id = AKIA123\naws_secret_access_key = secret\n",
			expectErr:   false,
		},
		{
			name:        "Valid_temp_session_credentials",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\naws_session_token = token==\naws_session_expiration = " + future + "\n",
			expectErr:   false,
		},
		{
			name:        "Expired_temp_session_credentials",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\naws_session_token = token==\naws_session_expiration = " + past + "\n",
			expectErr:   true,
		},
		{
			name:        "Expired_x_security_token_expires",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\naws_session_token = token==\nx_security_token_expires = " + past + "\n",
			expectErr:   true,
		},
		{
			name:        "Incomplete_temp_session_missing_secret",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_session_token = token==\n",
			expectErr:   true,
		},
		{
			name:        "Incomplete_temp_session_ASIA_without_token",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\n",
			expectErr:   true,
		},
		{
			name:        "Empty_session_token",
			sectionName: "temp",
			iniData:     "[temp]\naws_access_key_id = ASIA123\naws_secret_access_key = secret\naws_session_token = \n",
			expectErr:   true,
		},
		{
			name:        "Config_only_assume_role_profile",
			sectionName: "profile app",
			iniData:     "[profile app]\nrole_arn = arn:aws:iam::123456789012:role/MyRole\nsource_profile = default\n",
			expectErr:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ini.InsensitiveLoad([]byte(tc.iniData))
			require.NoError(t, err)
			secErr := validateProfileSection(cfg.Section(tc.sectionName))
			if tc.expectErr {
				assert.Error(t, secErr)
			} else {
				assert.NoError(t, secErr)
			}
		})
	}
}

func TestGetLocalAwsProfilesFromFiles_TempProfiles(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	credsPath := filepath.Join(tmpDir, "credentials")

	future := time.Now().Add(1 * time.Hour).UTC().Format(time.RFC3339)
	past := time.Now().Add(-1 * time.Hour).UTC().Format(time.RFC3339)

	require.NoError(t, os.WriteFile(configPath, []byte("[default]\nregion = eu-west-1\n"), 0600))
	credsContent := "" +
		"[default]\naws_access_key_id = AKIAVALID\naws_secret_access_key = secret\n\n" +
		"[expired-temp-1]\naws_access_key_id = ASIAEXP1\naws_secret_access_key = secret1\naws_session_token = tok1\naws_session_expiration = " + past + "\n\n" +
		"[expired-temp-2]\naws_access_key_id = ASIAEXP2\naws_secret_access_key = secret2\naws_session_token = tok2\n\n" +
		"[incomplete-temp]\naws_access_key_id = ASIAINC\naws_secret_access_key = secret3\n\n" +
		"[valid-temp-profile]\naws_access_key_id = ASIAVALID\naws_secret_access_key = secret4\naws_session_token = tok4==\naws_session_expiration = " + future + "\n"
	require.NoError(t, os.WriteFile(credsPath, []byte(credsContent), 0600))

	stsCalls := 0
	mockSts := func(p AwsProfiles) error {
		stsCalls++
		if p.Name == "expired-temp-2" {
			return errors.New("ExpiredToken: token has expired")
		}
		return nil
	}

	c := CommandOptions{Validate: false}
	profiles := c.getLocalAwsProfilesFromFiles([]string{configPath, credsPath}, mockSts)

	// expired-temp-1 and incomplete-temp fail local section check (no STS call),
	// expired-temp-2 fails mockSts, leaving default and valid-temp-profile.
	assert.Equal(t, 3, stsCalls)
	require.Len(t, profiles, 2)
	assert.Equal(t, "default", profiles[0].Name)
	assert.Equal(t, "valid-temp-profile", profiles[1].Name)
	assert.False(t, profiles[1].IsRole)
}

func TestGetLocalAwsProfilesFromFiles_AllInvalid(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config")
	credsPath := filepath.Join(tmpDir, "credentials")

	require.NoError(t, os.WriteFile(configPath, []byte(""), 0600))
	credsContent := "" +
		"[temp1]\naws_access_key_id = ASIA1\naws_secret_access_key = s1\naws_session_token = t1\n\n" +
		"[temp2]\naws_access_key_id = ASIA2\naws_secret_access_key = s2\naws_session_token = t2\n"
	require.NoError(t, os.WriteFile(credsPath, []byte(credsContent), 0600))

	c := CommandOptions{Validate: false}
	profiles := c.getLocalAwsProfilesFromFiles([]string{configPath, credsPath}, func(p AwsProfiles) error {
		return errors.New("ExpiredToken")
	})
	assert.Empty(t, profiles)
}

func TestXinAwsProfiles(t *testing.T) {
	profiles := []AwsProfiles{
		{Name: "dev-2", ConfProfile: "dev-2"},
		{Name: "dev", ConfProfile: "profile dev"},
	}
	idx, found := XinAwsProfiles("dev", profiles)
	assert.True(t, found)
	assert.Equal(t, 1, idx)
}
