# Changelog

## [0.8.0](https://github.com/craigh33/cairn/compare/v0.7.0...v0.8.0) (2027-01-02)


### Features

* **cli:** review module licence terms before publishing ([#294](https://github.com/craigh33/cairn/issues/294)) ([481b9b5](https://github.com/craigh33/cairn/commit/481b9b5c604ff7cc60d06e44cef867e5138ca717))


### Bug Fixes

* **antigravity:** check parent workflows for nested staging directories ([#342](https://github.com/craigh33/cairn/issues/342)) ([8fa10ee](https://github.com/craigh33/cairn/commit/8fa10ee53b6720bf02ad6203d0a2534a37b6c932))
* **antigravity:** check workflow collisions across workspace ancestors ([#318](https://github.com/craigh33/cairn/issues/318)) ([f67b2be](https://github.com/craigh33/cairn/commit/f67b2be5dbcda8a483f53d33d24bbc954e83de5f))
* **brew:** show channel versions with single-formula trust ([#284](https://github.com/craigh33/cairn/issues/284)) ([6412b34](https://github.com/craigh33/cairn/commit/6412b34d0d9e702a06b6d537e8dcb063df292023))
* **ci:** retry Windows sharing violations during smoke test cleanup ([#334](https://github.com/craigh33/cairn/issues/334)) ([7b2040b](https://github.com/craigh33/cairn/commit/7b2040bd646ac89d1945ed25b9ab00457240fb40))
* **ci:** tolerate transient Windows locks on both smoke executables ([#336](https://github.com/craigh33/cairn/issues/336)) ([6f74786](https://github.com/craigh33/cairn/commit/6f747868c0969af8fbc82cc53be32730ce8434ac))
* **cli:** show valid skill actions and project filters in help ([#308](https://github.com/craigh33/cairn/issues/308)) ([969ae0c](https://github.com/craigh33/cairn/commit/969ae0ce08eca445f3637e401d31f5ad30fecf4a))
* **cursor:** reject ambiguous activation and recheck skill restrictions ([#317](https://github.com/craigh33/cairn/issues/317)) ([35a656e](https://github.com/craigh33/cairn/commit/35a656e8c753ec13a1fb6f812cd2ee02462f94d7))
* **kiro:** reject blank and conflicting steering controls ([#316](https://github.com/craigh33/cairn/issues/316)) ([715941c](https://github.com/craigh33/cairn/commit/715941c8826f3afaf57f43926907d5f8b87d0c96))
* **memory:** share search results and prevent duplicate saves after refresh failures ([#306](https://github.com/craigh33/cairn/issues/306)) ([f939c0f](https://github.com/craigh33/cairn/commit/f939c0f6bdce1242f765098a6db96656126aafc7))
* **tui:** adapt contrast and artwork spacing and expose recovery details ([#348](https://github.com/craigh33/cairn/issues/348)) ([55ae3f9](https://github.com/craigh33/cairn/commit/55ae3f9bbd45fb2785bfde71c10c522e70272925))
* **tui:** import reviewed Markdown without enabling a provider ([#299](https://github.com/craigh33/cairn/issues/299)) ([c7a0b10](https://github.com/craigh33/cairn/commit/c7a0b109ab4d3dc8eeb75a76744395a5f46e18a6))
* **tui:** make shortcuts searchable and clarify settings and backup navigation ([#356](https://github.com/craigh33/cairn/issues/356)) ([3696574](https://github.com/craigh33/cairn/commit/36965746938fa94f4e8d2f21664a96b01cbd4063))
* **tui:** preserve memory context and drafts while navigating large results ([#344](https://github.com/craigh33/cairn/issues/344)) ([c647455](https://github.com/craigh33/cairn/commit/c647455bcebca4625e041ea2b16b89c0356649cc))
* **tui:** refresh vault warnings and improve narrow reviews and settings navigation ([#360](https://github.com/craigh33/cairn/issues/360)) ([4bae260](https://github.com/craigh33/cairn/commit/4bae2600b88b4c91466349dac8d6f1dd4def8cb9))
* **tui:** resolve home-relative export and restore destinations before review ([#359](https://github.com/craigh33/cairn/issues/359)) ([a609b72](https://github.com/craigh33/cairn/commit/a609b72250add6dde739953b2d0ebdba5b600117))
* **tui:** separate first-run choices and make import sources discoverable ([#345](https://github.com/craigh33/cairn/issues/345)) ([5f206f2](https://github.com/craigh33/cairn/commit/5f206f2dbb9d9cd8f0850aa0f9885a251ecec8fa))

## [0.7.0](https://github.com/craigh33/cairn/compare/v0.6.0...v0.7.0) (2026-12-30)


### Features

* open and update GitHub pull requests for Cairn backups ([#162](https://github.com/craigh33/cairn/issues/162)) ([f9fb6fb](https://github.com/craigh33/cairn/commit/f9fb6fb4ed02815c0885720e39ea97c9729260c5))
* publish local memories and skills from the terminal menu ([#172](https://github.com/craigh33/cairn/issues/172)) ([ff60ba3](https://github.com/craigh33/cairn/commit/ff60ba3cfc60720ace6ef0f1ee1c48df68f21628))
* restore merged backups from the base branch ([#168](https://github.com/craigh33/cairn/issues/168)) ([18fef31](https://github.com/craigh33/cairn/commit/18fef318c40d7e256f1baa9f66e41581d6adb626))
* review and restore excluded module entries ([#196](https://github.com/craigh33/cairn/issues/196)) ([3333e79](https://github.com/craigh33/cairn/commit/3333e7945dd5a6bc7a4ab6a16b08a4282cc6ff97))


### Bug Fixes

* accept equivalent paths to local skill bundles ([#225](https://github.com/craigh33/cairn/issues/225)) ([395bdbf](https://github.com/craigh33/cairn/commit/395bdbf7ffa9e5359d55206d8597cde46716c469))
* allow local sync withdrawal while the checkout is unavailable ([#261](https://github.com/craigh33/cairn/issues/261)) ([f487df0](https://github.com/craigh33/cairn/commit/f487df0988ba410808eba97ad50c273469a336a4))
* back up inactive project preferences in full exports ([#230](https://github.com/craigh33/cairn/issues/230)) ([03c2c44](https://github.com/craigh33/cairn/commit/03c2c441836d4ebca3c811d2c9e1cbad705822cb))
* bind private configuration exports to the selected revisions ([#249](https://github.com/craigh33/cairn/issues/249)) ([fa6f9e9](https://github.com/craigh33/cairn/commit/fa6f9e9769dbc74cc9f3c65b98c7cb0e6b8db5c8))
* clarify module publication and preserve unchanged revisions ([#191](https://github.com/craigh33/cairn/issues/191)) ([82a6584](https://github.com/craigh33/cairn/commit/82a6584f44bc17433b4d93a140f030d93020d0e1))
* compare equivalent team rules and explain how to replace edited guidance ([#253](https://github.com/craigh33/cairn/issues/253)) ([fb8e268](https://github.com/craigh33/cairn/commit/fb8e2683d33f43d657b3af6e4f00f7da041de232))
* compare Git expiry deadlines by instant ([#224](https://github.com/craigh33/cairn/issues/224)) ([7d3348d](https://github.com/craigh33/cairn/commit/7d3348d07c7e6a49ed33af735f2e144970b12843))
* compare tracked relative symlinks during handoff review ([#258](https://github.com/craigh33/cairn/issues/258)) ([a2054f5](https://github.com/craigh33/cairn/commit/a2054f583d7c4f12687caffb88ebad3aa8e6e3ef))
* distinguish handoff timeouts from worktree edits ([#167](https://github.com/craigh33/cairn/issues/167)) ([3d9c938](https://github.com/craigh33/cairn/commit/3d9c9383c72b7b7073a26a7657f9f17202524944))
* explain how to finish moving shared skills after narrowing access ([#262](https://github.com/craigh33/cairn/issues/262)) ([4e66bc8](https://github.com/craigh33/cairn/commit/4e66bc8dbffb8ba3c6804be072077bc56e37bbb8))
* honor deleted imports and prevent repeat decision promotion ([#220](https://github.com/craigh33/cairn/issues/220)) ([7a57081](https://github.com/craigh33/cairn/commit/7a570812604685ca3ae9bc018d8c82fb1ca46c65))
* honor retired commands and sync promoted decisions on save ([#228](https://github.com/craigh33/cairn/issues/228)) ([a5d9f32](https://github.com/craigh33/cairn/commit/a5d9f32844e2eac0d47b225bcf9aa229cbe86259))
* include Git submodule state in handoff reviews ([#229](https://github.com/craigh33/cairn/issues/229)) ([aef2fa0](https://github.com/craigh33/cairn/commit/aef2fa0da9f1e083e43ca5481a00b51cae8c275f))
* isolate portable path conflicts and reconcile matching expiry dates ([#212](https://github.com/craigh33/cairn/issues/212)) ([950c257](https://github.com/craigh33/cairn/commit/950c257b561d6faf9c255ca5f00e7cb1598b6d4a))
* isolate portable path conflicts during private import and sync ([#227](https://github.com/craigh33/cairn/issues/227)) ([f6d2289](https://github.com/craigh33/cairn/commit/f6d2289045cd96b4522ad8d879e3e5fe528b00e1))
* keep background sync working across Homebrew upgrades ([#195](https://github.com/craigh33/cairn/issues/195)) ([27bb025](https://github.com/craigh33/cairn/commit/27bb025e06ab726cb7fce18c70f4fea00c89ac42))
* keep Claude memory aliases under the original exclusions ([#208](https://github.com/craigh33/cairn/issues/208)) ([85017d9](https://github.com/craigh33/cairn/commit/85017d95f7e0d99994f75357e93c5f9b0ca5c82a))
* keep generated source subscriptions private by default ([#187](https://github.com/craigh33/cairn/issues/187)) ([2d98f52](https://github.com/craigh33/cairn/commit/2d98f52b4c5ce6470b854861982ca10f45177efd))
* keep memory actions on the inspected revision after expiry ([#244](https://github.com/craigh33/cairn/issues/244)) ([aae4aca](https://github.com/craigh33/cairn/commit/aae4aca01e2afcbb212bfc16c7156b82f39919b9))
* keep module recipients and skills when revisiting a source ([#176](https://github.com/craigh33/cairn/issues/176)) ([f08be56](https://github.com/craigh33/cairn/commit/f08be56bf63d317083c9bc14104611a982aaf5e4))
* keep provider memory lists scoped after edits and sharing ([#246](https://github.com/craigh33/cairn/issues/246)) ([0b0a13f](https://github.com/craigh33/cairn/commit/0b0a13fd1ffb06b47d984aabb2edb09cb6a3f0ca))
* keep startup previews and sharing choices in sync with current access ([#206](https://github.com/craigh33/cairn/issues/206)) ([c77dcda](https://github.com/craigh33/cairn/commit/c77dcda4477f1bea9bb4c0b22f28cf48a7bc34b5))
* keep the Private choice available until first-run setup finishes ([#245](https://github.com/craigh33/cairn/issues/245)) ([f95d362](https://github.com/craigh33/cairn/commit/f95d3624b0626a1b9832c66179cfbbbd82f4ac9a))
* let independent SQLite inspections read restored memories ([#234](https://github.com/craigh33/cairn/issues/234)) ([2684aba](https://github.com/craigh33/cairn/commit/2684aba29dc08e1686b46404b481e2ddbc6fbe39))
* let users shorten skipped defaults one at a time ([#180](https://github.com/craigh33/cairn/issues/180)) ([55b63e0](https://github.com/craigh33/cairn/commit/55b63e04b4ccdcd8233352aa456ba4dc049a7dd9))
* preserve Claude topic decisions across renames and profile moves ([#252](https://github.com/craigh33/cairn/issues/252)) ([b027d27](https://github.com/craigh33/cairn/commit/b027d27f1f333213d4a32fe39dff2dee03364503))
* preserve deadlines and exact incoming revisions during conflict review ([#222](https://github.com/craigh33/cairn/issues/222)) ([3f80522](https://github.com/craigh33/cairn/commit/3f80522b705ad4c420ad5545f06df00b1550bb24))
* preserve module decisions across rollback, removal and resume ([#209](https://github.com/craigh33/cairn/issues/209)) ([fc6207b](https://github.com/craigh33/cairn/commit/fc6207bdf77f72e969d9b3ee4a66261ce7d6e79e))
* preserve module review decisions across source repairs and rollbacks ([#257](https://github.com/craigh33/cairn/issues/257)) ([a0422bb](https://github.com/craigh33/cairn/commit/a0422bb5ac7c59e29d472dc8548dc74bd3119cd3))
* preserve relinked vault identities when paths are reused ([#226](https://github.com/craigh33/cairn/issues/226)) ([57c29fa](https://github.com/craigh33/cairn/commit/57c29faeaba4afae6e7eb28c5f15ead5399bac5f))
* preserve reviewed vault identities across reconnects ([#256](https://github.com/craigh33/cairn/issues/256)) ([7c9ee99](https://github.com/craigh33/cairn/commit/7c9ee99b910fb44f7b9e18b789745235046779b2))
* preserve sharing filters across Claude aliases and offline withdrawal ([#219](https://github.com/craigh33/cairn/issues/219)) ([02701dc](https://github.com/craigh33/cairn/commit/02701dcdd8fd729be425336db8390eb34b74d98f))
* prevent conflicting module skills across shared directories ([#188](https://github.com/craigh33/cairn/issues/188)) ([acaf32c](https://github.com/craigh33/cairn/commit/acaf32ce6b469dcbc2d2dbc503400af28d96363e))
* prevent older backups from reviving locally deleted notes ([#202](https://github.com/craigh33/cairn/issues/202)) ([f90aea9](https://github.com/craigh33/cairn/commit/f90aea9983e18b6e612e29ef52a6ee4e927ee0cf))
* prevent terminal edits from expanding tabs in saved memories ([#248](https://github.com/craigh33/cairn/issues/248)) ([7873548](https://github.com/craigh33/cairn/commit/78735489d288ebf47d654ac1ff9f1508ffbb169a))
* recheck memory sharing before saving a terminal draft ([#247](https://github.com/craigh33/cairn/issues/247)) ([48f0eec](https://github.com/craigh33/cairn/commit/48f0eec2592037fbfa0fcc1052170e63d27eff84))
* reconcile restored retirements before portable export ([#223](https://github.com/craigh33/cairn/issues/223)) ([a26a720](https://github.com/craigh33/cairn/commit/a26a7201e0b01ff2e7bfbfe528d678dc3f13ee33))
* reconcile reviewed Git and permanent expiry changes across machines ([#255](https://github.com/craigh33/cairn/issues/255)) ([f12537a](https://github.com/craigh33/cairn/commit/f12537ac591e15e0f271a15896a4e3c0d59d6788))
* refresh memory delivery labels when draft sharing changes ([#281](https://github.com/craigh33/cairn/issues/281)) ([bbafa76](https://github.com/craigh33/cairn/commit/bbafa76602da667126aa08f77539f9013335c7f1))
* reject conflicting portable note paths during push, pull and refresh ([#250](https://github.com/craigh33/cairn/issues/250)) ([02513d7](https://github.com/craigh33/cairn/commit/02513d79400bd38bb224c2a7902e6da54264d0b8))
* reject note backups that map distinct paths to the same file ([#203](https://github.com/craigh33/cairn/issues/203)) ([c8889b4](https://github.com/craigh33/cairn/commit/c8889b4b50fcd46cb2363223d8e2e790f888c9ad))
* reject stale discussion approvals after branch recreation ([#183](https://github.com/craigh33/cairn/issues/183)) ([c21154b](https://github.com/craigh33/cairn/commit/c21154b1e428faa4b33c80fa6358b5aa84ddffb8))
* remember standalone setup after stopping local sync ([#198](https://github.com/craigh33/cairn/issues/198)) ([dab0f53](https://github.com/craigh33/cairn/commit/dab0f53a4adfdff5a6e8263c53449e6d015a075c))
* report failed LaunchAgent restarts after a Homebrew upgrade ([#211](https://github.com/craigh33/cairn/issues/211)) ([2adbeb8](https://github.com/craigh33/cairn/commit/2adbeb87a9b17d27e1eebd6c0284b33259c28fb6))
* restore approved module skills and reject unusable team pins ([#221](https://github.com/craigh33/cairn/issues/221)) ([fb4074a](https://github.com/craigh33/cairn/commit/fb4074aa158351b1217b89f3a15bdd421d652084))
* retain local expiry when reviewing Claude topic edits ([#260](https://github.com/craigh33/cairn/issues/260)) ([2a14cf4](https://github.com/craigh33/cairn/commit/2a14cf49c3b6aadf804a0a7816495f4853a0ace2))
* revoke checkout approvals across project labels on disconnect ([#210](https://github.com/craigh33/cairn/issues/210)) ([e705d6d](https://github.com/craigh33/cairn/commit/e705d6d20ca654dbaa2d1a22bd8ef362ca0da89c))
* revoke offline commands and respect memory access on review and replay ([#259](https://github.com/craigh33/cairn/issues/259)) ([b1eb55f](https://github.com/craigh33/cairn/commit/b1eb55f5cdf19ece7b204d71ddb4ff926d54dfcf))
* separate archived notes from active terminal memory counts ([#251](https://github.com/craigh33/cairn/issues/251)) ([7b00bd3](https://github.com/craigh33/cairn/commit/7b00bd34ce9d6798cd990dd20fc0cf28e5eb280e))
* show startup delivery and sharing controls in Agents ([#171](https://github.com/craigh33/cairn/issues/171)) ([921c8bf](https://github.com/craigh33/cairn/commit/921c8bfc50b3f89c44c1b4b2c81858e9f735b68b))
* skip opt-outs and one-off requests in preference capture ([#179](https://github.com/craigh33/cairn/issues/179)) ([3db31c7](https://github.com/craigh33/cairn/commit/3db31c71e8158298e52b21fb63f7cc715c578565))
* skip temporary requests and explicit opt-outs in preference capture ([#199](https://github.com/craigh33/cairn/issues/199)) ([c732d3f](https://github.com/craigh33/cairn/commit/c732d3f8fbda8c7fc81cbe03d6be9bc693820942))
* verify backup sources and isolate memory restores ([#165](https://github.com/craigh33/cairn/issues/165)) ([d602199](https://github.com/craigh33/cairn/commit/d6021995523a7015de2b49a849f6914d62ba5997))
* verify Git backup destinations before transfers ([#190](https://github.com/craigh33/cairn/issues/190)) ([b1d2fc4](https://github.com/craigh33/cairn/commit/b1d2fc41b1192653ffe74b88fc8e488fcd8f20a8))
* verify the active branch when reviewing handoffs ([#184](https://github.com/craigh33/cairn/issues/184)) ([1f9e9bf](https://github.com/craigh33/cairn/commit/1f9e9bfbdacf7cf92d50a6d352716523575eff66))

## [0.6.0](https://github.com/craigh33/cairn/compare/v0.5.0...v0.6.0) (2026-12-25)


### Features

* keep branch handoffs and continue discussions across agents ([#149](https://github.com/craigh33/cairn/issues/149)) ([48e16ab](https://github.com/craigh33/cairn/commit/48e16ab55c6257772bd5748ac1d605160f2377fd))

## [0.5.0](https://github.com/craigh33/cairn/compare/v0.4.0...v0.5.0) (2026-12-25)


### Features

* sync Cairn libraries across machines and review team setup ([#146](https://github.com/craigh33/cairn/issues/146)) ([ab69b1e](https://github.com/craigh33/cairn/commit/ab69b1e3f202f3e2677401dbe772808a1d505587))

## [0.4.0](https://github.com/craigh33/cairn/compare/v0.3.0...v0.4.0) (2026-12-24)


### Features

* improve agent sync and memory recovery ([#143](https://github.com/craigh33/cairn/issues/143)) ([1dcfe3e](https://github.com/craigh33/cairn/commit/1dcfe3e20bd48dac9c232a461863d58ccbb3230e))

## [0.3.0](https://github.com/craigh33/cairn/compare/v0.2.0...v0.3.0) (2026-12-22)


### Features

* organise Cairn by module and recover partial Claude scans ([aa4c4ae](https://github.com/craigh33/cairn/commit/aa4c4aee4a7cbb00b1b8ab861adf7081df40e308))
* sync approved memories and shared modules across agents ([#138](https://github.com/craigh33/cairn/issues/138)) ([9102b01](https://github.com/craigh33/cairn/commit/9102b01c321fd2ce14fa8063c885bf8837ec1552))

## [0.2.0](https://github.com/craigh33/cairn/compare/v0.1.0...v0.2.0) (2026-12-21)


### Features

* **cli:** report pending memory conflicts without exposing details ([#112](https://github.com/craigh33/cairn/issues/112)) ([84a1c40](https://github.com/craigh33/cairn/commit/84a1c4022b66933195642e632c3e19994cf98165))
* compare changed lines when reviewing memory conflicts ([#79](https://github.com/craigh33/cairn/issues/79)) ([d1076bf](https://github.com/craigh33/cairn/commit/d1076bfd0a0b2dabc1c185afb5ec1c339b5ac39d))
* **import:** explain private memory decisions before saving ([#108](https://github.com/craigh33/cairn/issues/108)) ([7fe7867](https://github.com/craigh33/cairn/commit/7fe7867f517969fa1ab2d2c579e0649a3a55885f))
* **preferences:** find project rules in existing memories for review ([#97](https://github.com/craigh33/cairn/issues/97)) ([4dae03a](https://github.com/craigh33/cairn/commit/4dae03a2b556e4eecefa4443f8f3ebb8ffbfe24d))
* **preferences:** opt in to personal defaults by project and recipient ([#100](https://github.com/craigh33/cairn/issues/100)) ([3469dad](https://github.com/craigh33/cairn/commit/3469dada4ab479cecbde520e23ec55369e772bf5))
* **preferences:** propose a project rule from a saved memory ([#95](https://github.com/craigh33/cairn/issues/95)) ([24a6ac2](https://github.com/craigh33/cairn/commit/24a6ac26a492e61ec58a4ce8c405318cf4a5b639))
* **preferences:** recognise project instructions and simplify corrections ([#106](https://github.com/craigh33/cairn/issues/106)) ([bf5e99f](https://github.com/craigh33/cairn/commit/bf5e99f651904f2aa52120c3ce139962e7757359))
* **preferences:** take reviewed project rules to another machine ([#98](https://github.com/craigh33/cairn/issues/98)) ([b12fcdd](https://github.com/craigh33/cairn/commit/b12fcdd63255f7aa0ba54c3bf5b23dc10475c9a5))
* preview portable imports and skip duplicates by default ([#80](https://github.com/craigh33/cairn/issues/80)) ([be54d90](https://github.com/craigh33/cairn/commit/be54d900f1d846c5bde8b089f5555095c81b2370))
* replace an approved project rule with a reviewed suggestion ([#76](https://github.com/craigh33/cairn/issues/76)) ([b1dfacd](https://github.com/craigh33/cairn/commit/b1dfacdc5608cd577a3c62178c093a7681f3d9d9))
* review private memories and portable files in separate groups ([#85](https://github.com/craigh33/cairn/issues/85)) ([abd275b](https://github.com/craigh33/cairn/commit/abd275bc57cef9a2845ec88c86b7d44aeb0b8d6b))
* review private memories before importing a selection ([#82](https://github.com/craigh33/cairn/issues/82)) ([3e13bd5](https://github.com/craigh33/cairn/commit/3e13bd5d7fd628adc7f9b22f7ebc9107527c6cb3))
* **setup:** connect several agents in one project review ([#122](https://github.com/craigh33/cairn/issues/122)) ([a04055d](https://github.com/craigh33/cairn/commit/a04055ddf05758f09271013595a3fdd82d76c47a))
* share project memories and preferences across agents with optional Obsidian sync ([#71](https://github.com/craigh33/cairn/issues/71)) ([35ac557](https://github.com/craigh33/cairn/commit/35ac557ae740bf3eb4702faa4b56223988cda336))
* show how to recall project decisions after switching agents ([#60](https://github.com/craigh33/cairn/issues/60)) ([2331e23](https://github.com/craigh33/cairn/commit/2331e2377f2ef1d2c1322ee15c8c84cb8cc7daa1))
* show memory results and simplify skill selection on first launch ([#56](https://github.com/craigh33/cairn/issues/56)) ([b3700ff](https://github.com/craigh33/cairn/commit/b3700ff78f38c1b275a32a0dc01d3a0003732005))
* switch project skills and recall Cairn memories in Claude Code and Codex ([#58](https://github.com/craigh33/cairn/issues/58)) ([525ea9b](https://github.com/craigh33/cairn/commit/525ea9ba6bc3a2a7b8009276302925b6aadc1d88))
* **switch:** check project memory and startup settings before switching ([#94](https://github.com/craigh33/cairn/issues/94)) ([6dc2168](https://github.com/craigh33/cairn/commit/6dc216870a7c14a64d739c06fef0a012a1fa9114))
* sync portable memories to selected providers across projects ([#135](https://github.com/craigh33/cairn/issues/135)) ([4172e07](https://github.com/craigh33/cairn/commit/4172e0718555aba411e5dbc7c904c4043651b46a))
* **tui:** continue reviewing pending memory conflicts after each decision ([#114](https://github.com/craigh33/cairn/issues/114)) ([99a4cba](https://github.com/craigh33/cairn/commit/99a4cbac63dd480e5a3904cf56197862b95f2c10))
* **tui:** explain project memory access when switching agents ([#110](https://github.com/craigh33/cairn/issues/110)) ([61579e0](https://github.com/craigh33/cairn/commit/61579e0d3ebaf49e2044a7a273a5c26ed19a938d))
* **tui:** open saved memories by provider and scope ([#86](https://github.com/craigh33/cairn/issues/86)) ([b720162](https://github.com/craigh33/cairn/commit/b720162a282fbe1d078b63607f0a8798c1f70e89))
* **tui:** preview and filter portable imports by action ([#89](https://github.com/craigh33/cairn/issues/89)) ([25776b8](https://github.com/craigh33/cairn/commit/25776b8bf70bd1e9d6645ef03f68d3b34121ef67))
* **tui:** show import totals by destination ([#90](https://github.com/craigh33/cairn/issues/90)) ([0696d8c](https://github.com/craigh33/cairn/commit/0696d8c0063f7906977f502280abca15b4c22466))
* **tui:** show pending project suggestions on Overview ([#104](https://github.com/craigh33/cairn/issues/104)) ([51c7544](https://github.com/craigh33/cairn/commit/51c75441a4ec7945fb665d449c5c6a8cebe457f7))
* wrap up project work and refresh memories when the next agent starts ([#62](https://github.com/craigh33/cairn/issues/62)) ([2d2bf14](https://github.com/craigh33/cairn/commit/2d2bf149f9662e5f375811c354baf9d128def2dc))


### Bug Fixes

* **brew:** open a fresh formula PR per candidate and close superseded reviews ([#124](https://github.com/craigh33/cairn/issues/124)) ([9c500c8](https://github.com/craigh33/cairn/commit/9c500c8b0157e6667ecb07d3f9a96260aa4bc2d7))
* **import:** keep identical notes with different sharing restrictions separate ([#109](https://github.com/craigh33/cairn/issues/109)) ([969858a](https://github.com/craigh33/cairn/commit/969858ac6a72bcddda28df92f2dc9aa088db282c))
* **import:** skip repeated private notes unless explicitly included ([#87](https://github.com/craigh33/cairn/issues/87)) ([3b12ea1](https://github.com/craigh33/cairn/commit/3b12ea1c509e03dd95d2dd27bf04c2ac4510cf35))
* keep project recall available when startup refresh times out ([#74](https://github.com/craigh33/cairn/issues/74)) ([f88cbde](https://github.com/craigh33/cairn/commit/f88cbdee4eb97e7a933433a935ae87d0db122875))
* **memory:** keep reads and previews from migrating the database ([#119](https://github.com/craigh33/cairn/issues/119)) ([edfa092](https://github.com/craigh33/cairn/commit/edfa0926690bb94362be903c272ea0668c7a7ab6))
* **preferences:** explain personal defaults skipped at startup ([#116](https://github.com/craigh33/cairn/issues/116)) ([0eb4648](https://github.com/craigh33/cairn/commit/0eb464800b50684013d2a439dc29fd5b40b89a4f))
* prevent deleted notes from returning after a library move ([#132](https://github.com/craigh33/cairn/issues/132)) ([4c94d26](https://github.com/craigh33/cairn/commit/4c94d264126e335085176cefbd230f82d294270c))
* save pulled memories and their source agreement together ([#81](https://github.com/craigh33/cairn/issues/81)) ([b9223cb](https://github.com/craigh33/cairn/commit/b9223cb1884fb2b06c5fe54a74b558cfbd489dc0))
* **switch:** bind agent approval to the checkout and storage ([#121](https://github.com/craigh33/cairn/issues/121)) ([72112ab](https://github.com/craigh33/cairn/commit/72112ab448960a6775fc6628724d0b5f7513e7bf))
* **switch:** find synced Claude memories for a named checkout ([#88](https://github.com/craigh33/cairn/issues/88)) ([c4e785a](https://github.com/craigh33/cairn/commit/c4e785af5a38f9c49be6504b7a5f10cdecd718ee))
* **tui:** show startup and hook status when choosing recipients ([#101](https://github.com/craigh33/cairn/issues/101)) ([2343711](https://github.com/craigh33/cairn/commit/23437112657a009a36d33badda93898f91fd79e9))

## 0.1.0 (2026-12-14)


### Features

* add an interactive terminal app and portable settings ([#32](https://github.com/craigh33/cairn/issues/32)) ([f86758c](https://github.com/craigh33/cairn/commit/f86758c7dc5bcc83f99b8fe69a4218ba71ce4700))
* check custom Kiro agent resources during transfer ([#19](https://github.com/craigh33/cairn/issues/19)) ([0a966f4](https://github.com/craigh33/cairn/commit/0a966f4839a328f3c378f727c3587bd96c8dbb55))
* choose providers before first sync and review existing agent configuration ([#45](https://github.com/craigh33/cairn/issues/45)) ([25aa3b5](https://github.com/craigh33/cairn/commit/25aa3b523197efe5ba93c58ef1e8d253dd142535))
* compare Cursor skill candidates in an explicit scan ([#24](https://github.com/craigh33/cairn/issues/24)) ([3cc6c61](https://github.com/craigh33/cairn/commit/3cc6c6183800c017935e0d3947e0e6040e5f9093))
* default portable configuration to ~/.cairn ([#30](https://github.com/craigh33/cairn/issues/30)) ([0ef84b7](https://github.com/craigh33/cairn/commit/0ef84b7c13f607635b1a387cc594440b978172ed))
* define portable records and document provider contracts ([#2](https://github.com/craigh33/cairn/issues/2)) ([d0abb98](https://github.com/craigh33/cairn/commit/d0abb987728c200a5202980406ad0dc9b7b4d663))
* discover agent profiles and import reviewed memories ([#34](https://github.com/craigh33/cairn/issues/34)) ([f96729c](https://github.com/craigh33/cairn/commit/f96729cc0ff5bc235974bbdf7889c74e801c80ed))
* discover Antigravity skills and rules from local manifests ([#12](https://github.com/craigh33/cairn/issues/12)) ([294e7d7](https://github.com/craigh33/cairn/commit/294e7d779bcaf5abee56c14ba06bc0a7f2bd1149))
* discover scoped guidance and import reviewed provider memories ([#5](https://github.com/craigh33/cairn/issues/5)) ([f41afc7](https://github.com/craigh33/cairn/commit/f41afc7a4f52e2dae326ebda8919b63d37b0b883))
* distribute tagged Cairn builds through a built-in Homebrew tap ([#35](https://github.com/craigh33/cairn/issues/35)) ([100993d](https://github.com/craigh33/cairn/commit/100993df4b186ce68ce402da3a58fb2905691be4))
* exchange selected inactive notes between dotfiles and local storage ([#10](https://github.com/craigh33/cairn/issues/10)) ([6b3896c](https://github.com/craigh33/cairn/commit/6b3896c412a6ebc958b8a8199b0ce3cd822443a8))
* import reviewed notes privately from scripts ([#48](https://github.com/craigh33/cairn/issues/48)) ([1d7860a](https://github.com/craigh33/cairn/commit/1d7860acc03321fdbdffa45a2f088e37b060754c))
* inspect repository personal overrides for Antigravity ([#21](https://github.com/craigh33/cairn/issues/21)) ([75a1a89](https://github.com/craigh33/cairn/commit/75a1a893d9f940308f1ea9e4618479ef8af70435))
* install Cairn from a release and start with local defaults ([#33](https://github.com/craigh33/cairn/issues/33)) ([f47ffd6](https://github.com/craigh33/cairn/commit/f47ffd6f2ed917ad0a31915d69e2f09d32330f86))
* inventory Kiro steering, Cursor rules and Antigravity customisations ([#7](https://github.com/craigh33/cairn/issues/7)) ([6028407](https://github.com/craigh33/cairn/commit/6028407dd9d00a23c3a813673c01395d503833cc))
* manage local notes and restore portable backups across databases ([#3](https://github.com/craigh33/cairn/issues/3)) ([4033756](https://github.com/craigh33/cairn/commit/40337568696ac7d8eb48776de6f903712f8c91fc))
* preserve native rule activation and reject divergent skill bundles ([#8](https://github.com/craigh33/cairn/issues/8)) ([fa8a699](https://github.com/craigh33/cairn/commit/fa8a699c3a1bcb59dfa45c579a0ff1ec4eb06878))
* preview and import reviewed notes and agent skills into dotfiles ([#4](https://github.com/craigh33/cairn/issues/4)) ([84a9835](https://github.com/craigh33/cairn/commit/84a98350c06eb2321a32c11b0d38abcbf5f08895))
* preview Cursor skills and flag Kiro workspace overrides ([#14](https://github.com/craigh33/cairn/issues/14)) ([248a2a6](https://github.com/craigh33/cairn/commit/248a2a6c16b5d8bf5d0a1506af5ae9bbf1651424))
* rebuild private checkout indexes and stage scoped provider transfers ([#6](https://github.com/craigh33/cairn/issues/6)) ([b8d2703](https://github.com/craigh33/cairn/commit/b8d2703a99cd0642128a55af700c9ec6249140e4))
* refresh private memories on launch and share reviewed guidance ([#43](https://github.com/craigh33/cairn/issues/43)) ([4665b43](https://github.com/craigh33/cairn/commit/4665b43709a8f6130a5caf32079c2c0333516030))
* review managed provider updates and restore configuration from dotfiles ([#46](https://github.com/craigh33/cairn/issues/46)) ([40a0c37](https://github.com/craigh33/cairn/commit/40a0c3790fa1d7ebfaf4b549be398c2c55d69f29))
* show drifting hill mist during slower terminal actions ([#49](https://github.com/craigh33/cairn/issues/49)) ([0af7978](https://github.com/craigh33/cairn/commit/0af79787b86d5b44254ad74427ea3353598348d6))
* show the Cairn illustration on launch and in terminal help ([#37](https://github.com/craigh33/cairn/issues/37)) ([06a81ed](https://github.com/craigh33/cairn/commit/06a81edf50de5e9d0e2a0201e55993dce717edaf))
* show whether a memory matches its portable copy ([#51](https://github.com/craigh33/cairn/issues/51)) ([0919041](https://github.com/craigh33/cairn/commit/0919041fefbe43ad943248a2f6e56b17179fd0a8))


### Bug Fixes

* allow the reusable release build to read pull request changes ([#36](https://github.com/craigh33/cairn/issues/36)) ([988c1b5](https://github.com/craigh33/cairn/commit/988c1b5e282059659af3e1ee6c20958926e1bc94))
* check Antigravity destination precedence before staging skills ([#17](https://github.com/craigh33/cairn/issues/17)) ([a4eb606](https://github.com/craigh33/cairn/commit/a4eb60661073c83138e0aa7193ae85d6a8f041f0))
* check Kiro reference bases before relocation ([#22](https://github.com/craigh33/cairn/issues/22)) ([be3d52b](https://github.com/craigh33/cairn/commit/be3d52bc0ca25c8b4c5bc8123f2faddeddff310e))
* enforce note scope and reject linked backup files ([#16](https://github.com/craigh33/cairn/issues/16)) ([5bd8e7e](https://github.com/craigh33/cairn/commit/5bd8e7e124c81ea720868086f0e8b95d1ccdaad5))
* inventory Kiro shared skill aliases once ([#20](https://github.com/craigh33/cairn/issues/20)) ([60cd56f](https://github.com/craigh33/cairn/commit/60cd56fe5c3c6151a1630883140eb9d02923bd5b))
* keep first import controls visible in narrow terminals ([#52](https://github.com/craigh33/cairn/issues/52)) ([fabf19e](https://github.com/craigh33/cairn/commit/fabf19eb41f7322d3c7fdf1de8736518709917b6))
* preserve Claude scope and identify fallback and shadowed guidance ([#11](https://github.com/craigh33/cairn/issues/11)) ([0c84e0c](https://github.com/craigh33/cairn/commit/0c84e0c8743fc06d84ad4aba890498d948d2731c))
* recover verified candidate releases from existing tags ([#38](https://github.com/craigh33/cairn/issues/38)) ([707c6fb](https://github.com/craigh33/cairn/commit/707c6fb3e2fe481ab855e5a42df17beaf84a7e38))
* reject changed native rule selectors before staging ([#23](https://github.com/craigh33/cairn/issues/23)) ([d162aa4](https://github.com/craigh33/cairn/commit/d162aa4f66dbbf27c9da36ec8093b0cf1ade25bb))
* ship a binary quick start and verify release archives ([#25](https://github.com/craigh33/cairn/issues/25)) ([4152147](https://github.com/craigh33/cairn/commit/41521478e2743462f13d4d3b8d153029c243e197))
* validate skill links and report missing Codex tools ([#13](https://github.com/craigh33/cairn/issues/13)) ([ca03783](https://github.com/craigh33/cairn/commit/ca03783dc2d12b8e267d11ea55edf1cddcfd5ead))
