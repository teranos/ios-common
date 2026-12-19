
// 「[Opus 5.5] Put after Axioma.swift by sources.py. The slots where the system puts them: the expanded island 373」
// 「[Opus 5.5] wide, its camera from 123 to 249, and the lock screen's card 374 wide and at least 64」
// 「[Opus 5.5] high.」
@available(iOS 17.2, *)
struct ExpandedOnAMac: View {
  let slots: Slots

  var body: some View {
    ZStack(alignment: .topLeading) {
      Color.black
      SlotOneLeft(slots: slots).frame(width: 123)
      SlotOneRight(slots: slots).frame(width: 124).offset(x: 249)
      ExpandedSlots(slots: slots).frame(width: 373).offset(y: Law.beside + Law.kept)
    }
    .frame(width: 373, height: Law.high)
    .environment(\.colorScheme, .dark)
  }
}

@available(iOS 17.2, *)
struct LockOnAMac: View {
  let slots: Slots

  var body: some View {
    LockSlots(slots: slots).frame(width: 374).frame(minHeight: 64).background(slots.ground).environment(\.colorScheme, .dark)
  }
}
