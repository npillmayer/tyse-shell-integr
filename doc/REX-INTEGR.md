# Rex Integration

The Rex project forcuses on one thing only: to be the multiplexer of the future. I trust Mitchell Hashimoto to get it right. I expext Rex to be the multiplexer-foundation of a lot of end-user applications, which have to orchestrate long-running processes. It just so happens that many people start using it for orchestrating AI sessions, but that will not be the final vision of Rex.

## Current State vs Future Vision

Rex is still beta, and that shows in a couple of aspects, from documentation diverging from actual behavior, to the still unclear future of "blocks". However, I will bet on Rex.  We will not be discouraged if a feature in Rex is not fully fleshed out or if there are shortcomings or obvious bugs in the implementation. They will get it right eventually, and our own system is still growing, too. Let's grow together.

## Opt-in Thinking

Our final target will be to use Rex as the integrating platform to orchestrate the components of our typesetting system. However, we do not have to wait for Rex's timeline and project progress. Our goal should be to create a suite of components, where each component does one job and does it well. But each component should be capable of communicating with its environment. At some point Rex will be the environment and it will channel the various communication pathways, but the absence of a receiver of the communication should not be a blocker to have the system working. It may be more manual work to set up the system and it may be tedious initially to create a new project, but it should be possible nevertheless.

The various components should make up a working solution, but in the future we may be able to opt-in to having an integration layer. So let's design each of our system components to be good communicators, and – as both projects advance – be good citizens of the maturing platform.