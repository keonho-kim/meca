# Verify the design hypothesis and the actual path
<!-- uses: accessibility audit testing -->

- Choose evidence proportional to the requested scope. A guide should help produce a useful application, not compliance with a case study or a low detector count. Distinguish a design shell, a functional frontend and a live service when stating what was verified.

## Use browser evidence

- Follow the [browser guidance](browser-tools.md) for relevant interaction checks. Check appearance using actual captures when available. Explain limitations if a visual check is unavailable.

## Check information and direction first

- Can a person identify the object/task, find decisive facts, make the needed comparison, recognize the next action and understand actual state? Is persistent context worth its width, and optional disclosure worth its extra travel? Do required and conditional regions still fit the requested path?

- Inspect proportion, type, density, alignment, image contribution, material, color and motion together. A palette swap cannot repair weak hierarchy. Minimalism still needs functional emphasis; multiple accents need stable meanings; editorial scale can deliberately trade first-viewport metadata density for reading/image focus.

- Use representative content with long titles, missing media, absent and large values, and realistic volume. Compare alternatives with task, data, state and viewport held stable. Record the source of the evidence and treat expected benefits as hypotheses until observed.

## Inspect painted states

- Check relevant laptop/wide dimensions and viewport heights, resized width, zoom and long content. Capture both the opening and the full page where the task extends below it. Inspect scrolling panes and focus, not just a composite image.

- Verify actual fonts, image/SVG loading, inherited/conditional theme roles and composited backgrounds. If a capture looks wrong, establish whether the failure is source behavior, missing resources, file-origin restrictions or capture geometry before changing the design to match an artifact.

- Check text and meaningful control or state contrast using WCAG 2.2 Contrast (Minimum) and Non-text Contrast. Distinguish decoration from a cue required to identify a control or state.

- Pointer targets follow the supported input and applicable criterion. WCAG 2.2 AA target size generally uses 24×24 CSS px with specified alternatives/exceptions; 44×44 is the enhanced criterion, not a universal AA minimum. Larger targets can be useful without making every dense desktop control a mobile-sized tile.

## Exercise the behavior that exists

| Feature | Representative check |
| --- | --- |
| Navigation/objects/views | Deep link, browser back, changed selection and coherent return scope |
| Query/facets | Later response cannot replace the current query; independent filter dimensions remain independent |
| Selection controls | Compare visible choices with a compact picker where useful. Check the focus, draft, committed value and recovery with representative options. |
| Input/form | IME, caret, validation and failure preserve useful work |
| Commitment | Confirmed, partial and unknown outcomes differ; uncertain side effects are not blindly replayed |
| Detail/overlay | Correct target, keyboard entry/exit, removed opener, dirty/pending close and focus return |
| Collection | Real counts, continuation, selected scope and long records remain understandable |
| Media | Matching preview, cached-ready image, missing/decode failure and stable geometry |
| Stages/progress/stream | Location, measured phase, observer connection and actual outcome remain distinct |
| Direct manipulation | Stable identity, non-drag alternative, interrupted movement and usable scale |
| Motion | Rapid reversal, selection changes, route exit and reduced motion preserve the current state. Check focus and the final state when an optional effect is unavailable. |
| Feedback | Important recovery persists; repeated events do not flood toasts or live announcements |

- Choose applicable failure states rather than implementing every row for a small change. Use existing accessible primitives; source ARIA attributes alone do not establish correct assistive behavior. State which keyboard, screen-reader and reduced-effects checks were actually run.

## Keep correctness and scope clear

- A design shell can illustrate a control/path with honest sample data. It does not establish authorization, real persistence, AI/SQL execution, document editing or export. A requested functional feature needs its actual integration checks; identify unresolved dependencies without extending into unrelated services.

- Preserve existing product facts and useful behavior during visual refinement. Fix an observed cause at its owner: shared visual role, repeated structure, local geometry or state model. Recheck the affected scope after correction rather than endlessly repeating an unchanged whole suite.

## Inspect cost where it matters

- Use the target project's build/type/lint checks when relevant. Measure rendering/loading/interaction or retention problems before adding caches, virtualization, concurrency or a new library. Check critical media/font priority, layout shift and realistic data volume, not one score alone.

- Inspect duplicate active DOM, retained snapshots, unbounded output/notifications and cleanup of requests, subscriptions, timers, observers, previews and animations. Expensive materials need representative evidence; a GPU-related property is not proof of speed.

## Report evidence honestly

- Classify verified, failed, not run and dependency-limited checks. Give a useful location, user effect, observed cause and correction for findings. Pattern warnings are prompts to inspect; explicit material can be valid while actual contrast/focus/false-state defects still need fixing.

- A source check establishes structure, a screenshot a painted state, interaction a tested path and user research an observed audience response. None alone certifies the whole product. Report completed work and practical limits in the user's language, including case-study tradeoffs rather than presenting an asset as the optimum design.
