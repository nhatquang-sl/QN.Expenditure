# 15: Delete the class-based form builder (contract)

**Spec:** `../../SPEC.md`, slice S13 (split: contract)

**What to build:** With every form migrated, the class-based form builder and its element classes are removed, so react-hook-form with Zod is the only way to build forms. The frontend guidance no longer mentions the builder.

**Blocked by:** 12 (Exchange setting form migration), 13 (Sync setting form migration), 14 (Spot grid create and update migration)

**Status:** ready-for-agent

- [ ] Nothing in the frontend imports the form builder, and it is deleted
- [ ] The frontend CLAUDE.md no longer describes the builder, and points to the shared fields and react-hook-form with Zod
- [ ] Lint, build and story tests pass
- [ ] Exchange setting, sync setting and spot grid forms work against the WebAPI after the deletion
