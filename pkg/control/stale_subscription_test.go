/*
==================================================================================
  Copyright (c) 2019 AT&T Intellectual Property.
  Copyright (c) 2019 Nokia

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
==================================================================================
*/

package control

import (
	"testing"
	"time"

	"gerrit.o-ran-sc.org/r/ric-plt/nodeb-rnib.git/entities"
	"gerrit.o-ran-sc.org/r/ric-plt/xapp-frame/pkg/xapp"
	"github.com/stretchr/testify/assert"
)

// -----------------------------------------------------------------------------
// Builds a Control with RNIB and SDL mocks of its own, so that these test
// cases neither see nor disturb the subscriptions of the other test cases.
// -----------------------------------------------------------------------------
func createStaleSubsTestControl() (*Control, *XappRnibMock) {

	rnibMock := new(XappRnibMock)
	rnibMock.Init()

	e2SubsDbMock := new(Mock)
	e2SubsDbMock.ResetTestSettings()

	restSubsDbMock := new(RestSubsDbMock)
	restSubsDbMock.ResetTestSettings()

	c := &Control{
		e2IfStateDb: rnibMock,
		e2SubsDb:    e2SubsDbMock,
		restSubsDb:  restSubsDbMock,
		Counters:    mainCtrl.c.Counters,
	}
	return c, rnibMock
}

// -----------------------------------------------------------------------------
// Stores a gNB in the mock RNIB, with the given time as the moment the node
// last changed connection state. A zero time leaves the timestamp unset, the
// way the RNIB record of a node that has never reported one looks.
// -----------------------------------------------------------------------------
func createGnbWithStatusUpdateTime(t *testing.T, rnibMock *XappRnibMock, ranName string, statusUpdated time.Time) {

	nodebInfo := xapp.RNIBNodebInfo{}
	nodebInfo.NodeType = xapp.RNIBNodeGNB
	nodebInfo.ConnectionStatus = entities.ConnectionStatus_CONNECTED
	nodebInfo.Ip = "localhost"
	nodebInfo.Port = 5656
	nodebInfo.Configuration = &xapp.RNIBNodebInfoGnb{Gnb: &xapp.RNIBGnb{}}
	if statusUpdated.IsZero() == false {
		nodebInfo.StatusUpdateTimeStamp = uint64(statusUpdated.UnixNano())
	}

	nbIdentity := &xapp.RNIBNbIdentity{
		InventoryName: ranName,
		GlobalNbId: &xapp.RNIBGlobalNbId{
			PlmnId: "001EF5",
			NbId:   "0045FE50",
		},
	}

	if err := rnibMock.XappRnibSaveNodeb(nbIdentity, &nodebInfo); err != nil {
		t.Errorf("TEST: XappRnibSaveNodeb() failed: %v", err)
	}
}

// -----------------------------------------------------------------------------
// Reads a creation time the way submgr writes and reads it, so that these
// test cases do not depend on the time zone of the machine running them.
// -----------------------------------------------------------------------------
func parseTestCreationTime(t *testing.T, created string) time.Time {

	parsed, err := time.ParseInLocation(restSubscriptionTimeLayout, created, time.Local)
	if err != nil {
		t.Fatalf("TEST: Cannot parse creation time %s: %v", created, err)
	}
	return parsed
}

// -----------------------------------------------------------------------------
func writeTestRESTSubscription(t *testing.T, c *Control, restSubId string, ranName string, created string, instanceIds []uint32) {

	restSubs := &RESTSubscription{
		Created:     created,
		Meid:        ranName,
		InstanceIds: instanceIds,
	}
	if err := c.WriteRESTSubscriptionToSdl(restSubId, restSubs); err != nil {
		t.Errorf("TEST: WriteRESTSubscriptionToSdl() failed: %s", err.Error())
	}
}

// -----------------------------------------------------------------------------
func verifyTestKeyCounts(t *testing.T, c *Control, expectedRestCount int, expectedE2Count int) {

	restCount, err := c.GetRESTKeyCount()
	if err != nil {
		t.Errorf("TEST: GetRESTKeyCount() failed: %s", err.Error())
	}
	assert.Equal(t, expectedRestCount, restCount)

	e2Count, err := c.GetE2KeyCount()
	if err != nil {
		t.Errorf("TEST: GetE2KeyCount() failed: %s", err.Error())
	}
	assert.Equal(t, expectedE2Count, e2Count)
}

// -----------------------------------------------------------------------------
// The E2 node restarted while submgr was down, so the stored subscription
// was created before the node last changed connection state. The node holds
// no subscription after its E2 Setup, so the stored records are discarded.
// -----------------------------------------------------------------------------
func TestPurgeStaleSubscriptionsFromSdlRemovesSubscriptionsOfRestartedE2Node(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	ranName := "RAN_NAME_RESTARTED_NODE"

	createGnbWithStatusUpdateTime(t, rnibMock, ranName, parseTestCreationTime(t, "2026-11-28 13:56:14.709"))

	subId := uint32(1)
	subs := GetSubscription(t, subId, subsResponse, "localhost:13560", ranName, "staleXid1")
	if err := c.WriteSubscriptionToSdl(subId, subs); err != nil {
		t.Errorf("TEST: WriteSubscriptionToSdl() failed: %s", err.Error())
	}
	writeTestRESTSubscription(t, c, "restSubIdStale", ranName, "2026-11-28 13:41:59.000", []uint32{subId})
	verifyTestKeyCounts(t, c, 1, 1)

	c.PurgeStaleSubscriptionsFromSdl()

	verifyTestKeyCounts(t, c, 0, 0)
}

// -----------------------------------------------------------------------------
// Only submgr restarted, so the stored subscription was created after the E2
// node last changed connection state. The node still holds the subscription
// and the stored records are kept.
// -----------------------------------------------------------------------------
func TestPurgeStaleSubscriptionsFromSdlKeepsSubscriptionsCreatedAfterTheLastConnection(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	ranName := "RAN_NAME_RUNNING_NODE"

	createGnbWithStatusUpdateTime(t, rnibMock, ranName, parseTestCreationTime(t, "2026-11-28 13:56:14.709"))

	subId := uint32(2)
	subs := GetSubscription(t, subId, subsResponse, "localhost:13560", ranName, "currentXid1")
	if err := c.WriteSubscriptionToSdl(subId, subs); err != nil {
		t.Errorf("TEST: WriteSubscriptionToSdl() failed: %s", err.Error())
	}
	writeTestRESTSubscription(t, c, "restSubIdCurrent", ranName, "2026-12-05 15:28:30.000", []uint32{subId})
	verifyTestKeyCounts(t, c, 1, 1)

	c.PurgeStaleSubscriptionsFromSdl()

	verifyTestKeyCounts(t, c, 1, 1)
}

// -----------------------------------------------------------------------------
// Only the E2 node that restarted is reported, the subscriptions of the other
// node are left alone.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesReportsOnlyTheRestartedE2Node(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	restartedRanName := "RAN_NAME_RESTARTED"
	runningRanName := "RAN_NAME_RUNNING"
	statusUpdated := parseTestCreationTime(t, "2026-11-28 13:56:14.709")

	createGnbWithStatusUpdateTime(t, rnibMock, restartedRanName, statusUpdated)
	createGnbWithStatusUpdateTime(t, rnibMock, runningRanName, statusUpdated)

	restSubscriptions := map[string]*RESTSubscription{
		"restSubIdStale":   {Created: "2026-11-28 13:41:59.000", Meid: restartedRanName},
		"restSubIdCurrent": {Created: "2026-12-05 15:28:30.000", Meid: runningRanName},
	}

	staleRanNames := c.GetStaleE2Nodes(restSubscriptions)

	assert.Equal(t, 1, len(staleRanNames))
	assert.True(t, staleRanNames[restartedRanName])
	assert.False(t, staleRanNames[runningRanName])
}

// -----------------------------------------------------------------------------
// An E2 node carrying no status update timestamp cannot be compared against,
// so its subscriptions are kept.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesKeepsE2NodeWithoutStatusUpdateTimeStamp(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	ranName := "RAN_NAME_WITHOUT_TIMESTAMP"

	createGnbWithStatusUpdateTime(t, rnibMock, ranName, time.Time{})

	restSubscriptions := map[string]*RESTSubscription{
		"restSubId1": {Created: "2026-11-28 13:41:59.000", Meid: ranName},
	}

	assert.Equal(t, 0, len(c.GetStaleE2Nodes(restSubscriptions)))
}

// -----------------------------------------------------------------------------
// An E2 node the RNIB cannot answer for cannot be compared against, so its
// subscriptions are kept.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesKeepsE2NodeMissingFromRnib(t *testing.T) {

	c, _ := createStaleSubsTestControl()

	restSubscriptions := map[string]*RESTSubscription{
		"restSubId1": {Created: "2026-11-28 13:41:59.000", Meid: "RAN_NAME_MISSING_FROM_RNIB"},
	}

	assert.Equal(t, 0, len(c.GetStaleE2Nodes(restSubscriptions)))
}

// -----------------------------------------------------------------------------
// A creation time that cannot be read is not evidence of a restart, so the
// subscriptions of the E2 node are kept.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesKeepsSubscriptionWithUnreadableCreationTime(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	ranName := "RAN_NAME_UNREADABLE_CREATION_TIME"

	createGnbWithStatusUpdateTime(t, rnibMock, ranName, parseTestCreationTime(t, "2026-11-28 13:56:14.709"))

	restSubscriptions := map[string]*RESTSubscription{
		"restSubId1": {Created: "", Meid: ranName},
	}

	assert.Equal(t, 0, len(c.GetStaleE2Nodes(restSubscriptions)))
}

// -----------------------------------------------------------------------------
// An E2 node with subscriptions on both sides of its last connection state
// change has not restarted with subscriptions outstanding, so all of its
// subscriptions are kept.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesKeepsE2NodeWithSubscriptionsOnBothSidesOfTheLastConnection(t *testing.T) {

	c, rnibMock := createStaleSubsTestControl()
	ranName := "RAN_NAME_SUBSCRIPTIONS_ON_BOTH_SIDES"

	createGnbWithStatusUpdateTime(t, rnibMock, ranName, parseTestCreationTime(t, "2026-11-28 13:56:14.709"))

	restSubscriptions := map[string]*RESTSubscription{
		"restSubIdOlder": {Created: "2026-11-28 13:41:59.000", Meid: ranName},
		"restSubIdNewer": {Created: "2026-12-05 15:28:30.000", Meid: ranName},
	}

	assert.Equal(t, 0, len(c.GetStaleE2Nodes(restSubscriptions)))
}

// -----------------------------------------------------------------------------
// A subscription naming no E2 node cannot be compared against and is kept.
// -----------------------------------------------------------------------------
func TestGetStaleE2NodesKeepsSubscriptionWithoutRanName(t *testing.T) {

	c, _ := createStaleSubsTestControl()

	restSubscriptions := map[string]*RESTSubscription{
		"restSubId1": {Created: "2026-11-28 13:41:59.000", Meid: ""},
	}

	assert.Equal(t, 0, len(c.GetStaleE2Nodes(restSubscriptions)))
}
