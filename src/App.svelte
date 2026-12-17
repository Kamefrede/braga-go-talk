<script lang="ts">
  import Reveal from 'reveal.js';
  import Highlight from 'reveal.js/plugin/highlight';
  import 'reveal.js/plugin/highlight/monokai.css';
  import Markdown from 'reveal.js/plugin/markdown';
  import 'reveal.js/theme/white.css';
  import { onMount, tick } from 'svelte';
  import './app.css';
  import Presentation from './Presentation.svelte';
  import { deckState } from './state/deck.svelte';

  onMount(async () => {
    await tick();

    const deck = new Reveal({
      plugins: [Markdown, Highlight],
    });

    deckState.deck = deck;

    await deck.initialize({
      progress: false,
      slideNumber: false,
      controls: false,
    });
  });
</script>

<div class="reveal">
  <div class="slides">
    <Presentation />
  </div>
</div>
