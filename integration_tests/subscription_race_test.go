package integrationtests

import (
	"testing"

	"github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/spine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

const (
	subscription_race_incoming_request_file_path = "./testdata/dd_subscriptionRequestCall_recv.json"
	subscription_race_result_success_file_path   = "./testdata/ec_subscriptionRequestCall_recv_result.json"
)

func TestSubscriptionRaceSuite(t *testing.T) {
	suite.Run(t, new(SubscriptionRaceSuite))
}

type SubscriptionRaceSuite struct {
	suite.Suite
	sut api.DeviceLocalInterface

	remoteSki string

	remoteDevice api.DeviceRemoteInterface
	writeHandler *WriteMessageHandler
}

func (s *SubscriptionRaceSuite) BeforeTest(suiteName, testName string) {
	s.sut, s.remoteSki, s.remoteDevice, s.writeHandler = beforeTest(1, model.FeatureTypeTypeDeviceDiagnosis, model.RoleTypeServer)
	initialCommunication(s.T(), s.remoteDevice, s.writeHandler)
}

func (s *SubscriptionRaceSuite) TestSubscriptionRaceConditionSimultaneousRequests() {
	// This test verifies the race condition fix where both devices try to subscribe simultaneously.
	// The key scenario: when a subscription is already established by an incoming request,
	// the subscribeResponseCallback should detect it and not call AddSubscription again.
	//
	// Test flow:
	// 1. Simulate incoming subscription request from remote device (adds subscription locally)
	// 2. Verify subscription exists
	// 3. The fix ensures that if subscribeResponseCallback is called with a success response
	//    for an outgoing subscription request, it will detect the existing subscription and
	//    return early without duplicating it.

	remoteDevice := s.sut.RemoteDeviceForSki(s.remoteSki)
	assert.NotNil(s.T(), remoteDevice)

	// Step 1: Simulate incoming subscription request from remote device
	// This adds the subscription locally (simulating Device B receiving Device A's request)
	msgCounter, _ := s.remoteDevice.HandleSpineMesssage(loadFileData(s.T(), subscription_race_incoming_request_file_path))
	waitForAck(s.T(), msgCounter, s.writeHandler)

	// Verify subscription was added by incoming request
	ddFeature := remoteDevice.FeatureByEntityTypeAndRole(
		remoteDevice.Entity(spine.NewAddressEntityType([]uint{1})),
		model.FeatureTypeTypeDeviceDiagnosis,
		model.RoleTypeClient)
	assert.NotNil(s.T(), ddFeature)

	// Get the local DeviceDiagnosis feature that should have the subscription
	localEntity := s.sut.Entity(spine.NewAddressEntityType([]uint{1}))
	assert.NotNil(s.T(), localEntity)
	localDDFeature := localEntity.FeatureOfTypeAndRole(model.FeatureTypeTypeDeviceDiagnosis, model.RoleTypeServer)
	assert.NotNil(s.T(), localDDFeature)

	// Verify subscription exists (added by incoming request)
	hasSubscription := localDDFeature.HasSubscriptionToRemote(ddFeature.Address())
	assert.True(s.T(), hasSubscription, "Subscription should exist after incoming request")

	// Step 2: Verify subscription count is correct
	// This ensures the subscription was added exactly once by the incoming request
	subscriptionData := s.sut.SubscriptionManager().SubscriptionsForRemoteDevice(remoteDevice)
	subscriptionCount := 0
	for _, sub := range subscriptionData {
		// Count subscriptions involving the DeviceDiagnosis feature
		if (sub.ServerAddress != nil && sub.ServerAddress.Feature != nil &&
			*sub.ServerAddress.Feature == *localDDFeature.Address().Feature) ||
			(sub.ClientAddress != nil && sub.ClientAddress.Feature != nil &&
				*sub.ClientAddress.Feature == *localDDFeature.Address().Feature) {
			subscriptionCount++
		}
	}
	// Should have exactly one subscription
	assert.Equal(s.T(), 1, subscriptionCount, "Subscription should be added exactly once by incoming request")

	// Note: The actual race condition fix is tested in the unit test.
	// This integration test verifies that subscriptions work correctly end-to-end.
	// The fix in subscribeResponseCallback ensures that if a subscription already exists
	// (from an incoming request), it won't be duplicated when the response callback is invoked.
}

