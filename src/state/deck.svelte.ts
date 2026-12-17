import type { RevealApi } from "reveal.js";

export const deckState: { deck: RevealApi | undefined } = $state({
  deck: undefined
})
