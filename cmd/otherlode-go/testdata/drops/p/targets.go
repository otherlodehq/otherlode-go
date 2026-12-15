package p

// Targets named live are called by code the compiler keeps.
// Targets named dead are called only by code it drops. Targets named late
// are called by a clause the compiler may or may not keep.

func deadAfterReturn()       {}
func deadAfterReturnDefer()  {}
func deadAfterReturnGo()     {}
func deadDefer()             {}
func deadFall1()             {}
func deadFall6()             {}
func deadFall7()             {}
func deadFor2()              {}
func deadFor3(int)           {}
func deadGo()                {}
func deadGoto()              {}
func deadIf4(int)            {}
func deadLit()               {}
func deadPanic1()            {}
func deadPanic2()            {}
func deadPanicBlock()        {}
func deadPanicIf()           {}
func deadSC1() bool          { return true }
func deadSC11()              {}
func deadSC12() bool         { return true }
func deadSC13()              {}
func deadSC2()               {}
func deadSC3() bool          { return true }
func deadSC5()               {}
func deadSC6() bool          { return true }
func deadSC8() bool          { return true }
func deadSC9()               {}
func deadSw3(int)            {}
func deadSwc3()              {}
func deadSz1()               {}
func deadSz2()               {}
func deadSz3() int           { return 0 }
func liveBoxAdd()            {}
func liveBoxClosure()        {}
func liveCase1() int         { return 0 }
func liveDefer()             {}
func liveDeferArg(int)       {}
func liveDeferArgValue() int { return 0 }
func liveDeferLit()          {}
func liveEmpty1()            {}
func liveEmpty2()            {}
func liveFall2()             {}
func liveFall3()             {}
func liveFall4()             {}
func liveFall5()             {}
func liveFall8()             {}
func liveFor1() int          { return 0 }
func liveFor4()              {}
func liveFor5(int)           {}
func liveFor6() bool         { return true }
func liveFor7()              {}
func liveGen1()              {}
func liveGenClosure()        {}
func liveGo()                {}
func liveGoArg(int)          {}
func liveGoArgValue() int    { return 0 }
func liveGotoDone()          {}
func liveIf1() int           { return 0 }
func liveIf2()               {}
func liveIf3() int           { return 0 }
func liveIf5()               {}
func liveInit1()             {}
func liveInit2()             {}
func liveL1()                {}
func liveL2()                {}
func liveL3()                {}
func liveLit()               {}
func liveLoop1()             {}
func liveLoop2()             {}
func liveNC1()               {}
func liveNC2()               {}
func lateNC3()               {}
func livePanicBlock()        {}
func livePanicShadow()       {}
func livePk1()               {}
func livePk2()               {}
func liveRange() int         { return 0 }
func liveRg1(int)            {}
func liveRg2(int)            {}
func liveRg3()               {}
func liveRg4()               {}
func liveSC10()              {}
func liveSC14() bool         { return true }
func liveSC15()              {}
func liveSC16() bool         { return true }
func liveSC17()              {}
func liveSC18() bool         { return true }
func liveSC19()              {}
func liveSC4()               {}
func liveSC7()               {}
func liveSel1(int)           {}
func liveSel2()              {}
func liveSel3()              {}
func liveSelValue() int      { return 0 }
func liveSw1() int           { return 0 }
func liveSw2(int)            {}
func liveSw4()               {}
func liveSwc1()              {}
func liveSwc2()              {}
func liveSwc4()              {}
func liveTS1(int)            {}
func liveTS2()               {}
func liveTS3()               {}
func liveTag() int           { return 0 }
