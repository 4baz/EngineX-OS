package webui

// What 45920f89a (= v5.4.0.4 for the stream overview) gives for TestStreamOverviewKeepsTheTrackGainEstimate's
// fixtures, measured on an ARM build host: Track Gain's overview estimate, and the sha256 of the drawn raw
// overview of the tracks within the grid. 7c5087cc2 gave -7.426350 / -8.282743 / -4.599237.
const (
	streamGainWantModerate = -18.720418
	streamGainWantQuiet    = -39.381385
	streamGainWantLoud     = -2.303457
	streamGainRawModerate  = "5a6306a6cda0c667c1758b8cbc5ef42966400e0b921a93355e03cdd765d2f04a"
	streamGainRawQuiet     = "96beff2c516398d4a8630327d7484d8dea790ecd37b4d3aba2a8d7ba243f8006"
)
