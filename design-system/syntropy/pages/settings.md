# Settings

Applies to `/admin/settings`. Use the current application theme and shared UI primitives as the visual authority: existing fonts, semantic light/dark tokens, square component geometry, uppercase tracked buttons and dialog headings, and underline inputs. Do not override component typography or introduce a settings-specific theme.

## Layout and navigation

- Group six sections under Organization, Payments, and Guest experience. Retain existing `?tab=` deep links and other query parameters.
- Use a quiet 208px navigation rail when the workspace has at least 56rem. Below that, use a labeled native section selector with full section names.
- Begin each section with its scope, heading, and one useful description. Focus the heading after changing sections.
- Organization settings apply to the current workspace. Portal appearance applies only to the selected site; always show the site and real router portal links.

## Forms and feedback

- Put the common task first. Use disclosures for secondary fields and focused drawers for provider/channel credentials.
- Use visible labels, contextual help, field errors, and actionable request errors. Keep drafts editable after a failed request.
- Save only the current form. Show unsaved, saving, and saved states. Provide Discard and prevent duplicate submission.
- Guard dirty edits when changing section/site/workspace, closing an editor, logging out, or leaving the page. Refresh uses the browser's native unsaved-change prompt.
- Controls are at least 44px tall; retain shared input and button typography. Use visible focus and reduced-motion support.
- Read-only roles see clear explanatory copy and cannot submit changes.

## Domain accuracy

- Keep credential configuration, test/live environment, and checkout enablement distinct. Never imply tested delivery or provider health without an API result.
- Display each provider's own webhook. Preserve configured secrets unless explicitly replaced. Confirm disabling the last enabled live provider.
- Preserve exact grace durations, including values that are not whole minutes. Show units and the backend's zero-duration behavior.
- Adding a member grants access immediately; do not describe it as an email invitation. Default to Viewer and explain password requirements truthfully.
- Portal preview uses sample data and is explicitly labeled. Publishing is site-specific. Logo upload currently replaces the public asset immediately; explain that Discard cannot undo the upload.
- Use an edit/preview switch on narrow screens and a split preview when the content container reaches 52rem. Preview controls switch sample views; simulated guest controls are inert.

## Validation

Use independent section loading/retry states. Verify query preservation, duration round trips, contract validation, dirty navigation, failed save recovery, provider-specific webhooks, and narrow-screen overflow. Validate with fixture data rather than modifying an operator's live configuration.

Implementation rationale: [settings redesign plan](../../../docs/design/2026-10-09-settings-ux-redesign.md).
