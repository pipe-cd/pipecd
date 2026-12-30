---
date: 2026-12-22
title: "PipeCD 2026 Wrapped: The Year in Numbers"
linkTitle: "PipeCD 2026 Wrapped"
weight: 964
description: "91 contributors, 81 of them new, and two LFX mentees who became maintainers. A look back at PipeCD in 2026."
author: Ayush More ([@Ayushmore1214](https://github.com/Ayushmore1214))
categories: ["Announcement"]
tags: ["Community", "Year in Review", "LFX Mentorship", "PipeCD"]
---

At the end of 2025, PipeCD was in the middle of a big change. We had recently released the first alpha of pipedv1, the new plugin-based piped, and most of the work on it came from a small core team.

2026 was different. **91 people** got a pull request merged this year, up from 38 in 2025. **81 of them** were contributing to PipeCD for the first time. People opened 345 issues, more than three times as many as last year. And two of our LFX mentees built new plugins for Amazon ECS and multi-cluster Kubernetes, then became maintainers in June.

## 2026 by the numbers

**More people, and most of them new.** 65% of the pull requests merged this year (280 of 434, not counting bots) came from first-time contributors. 20 people got five or more merged.

![PipeCD in 2025 vs 2026. Contributors: 38 to 91. First-time contributors: 22 to 81. Issues opened: 98 to 345. People who opened an issue: 27 to 114. People who reviewed a merged PR: 13 to 20. Merged PRs excluding bots: 709 to 434. New forks: 51 to 247.](/images/pipecd-2026-wrapped-vs-2025.svg)

*A contributor is anyone with at least one merged pull request. A first-time contributor had never had a pull request merged in the pipe-cd organization before.*

![Grouped bar chart of contributors per month. 2025 stays between 2 and 15 a month. 2026 starts at 9, passes every 2025 month from July on and ends at 34 in December.](/images/pipecd-2026-wrapped-contributors-by-month.svg)

Every month from July had more contributors than the best month of 2025. In December we had 34 contributors. A year earlier we had 2.

**One number went down.** Not counting bots, we merged fewer pull requests this year: 434, down from 709. In 2025, a few maintainers wrote most of the code: 531 of the 709 pull requests. In 2026, much more of the work came from the community, spread across 84 people instead of 34. The downside: a pull request now takes about six days to merge, compared with half a day in 2025.

### Fun facts

- **Busiest day: August 22.** We merged 19 pull requests the day before v0.58.0 came out. 5 people got their first pull request merged that day.
- **PipeCD is a weekend project too.** 40% of pull requests (172 of 434) were merged on a Saturday or Sunday. Sunday was the busiest day of the week.
- **Longest streak: 11 days.** From August 17 to 27, we merged at least one pull request every day.
- **Merged on 185 days.** On about half the days of the year, at least one pull request was merged, counting bots.
- **Most patient pull request:** [#6595](https://github.com/pipe-cd/pipecd/pull/6595) added more ways to install piped. It stayed open for 9 months and got 25 comments before it was merged on December 15.
- **First and last:** the first pull request merged in 2026 ([#6402](https://github.com/pipe-cd/pipecd/pull/6402)) was reverted five hours later ([#6404](https://github.com/pipe-cd/pipecd/pull/6404)). The last one before this post ([#7899](https://github.com/pipe-cd/pipecd/pull/7899)) keeps the Istio traffic split in place during a multi-cluster rollout.
- **Our busiest contributor is a bot.** Dependabot got 276 dependency updates merged, more than any person. Kidding: our busiest human contributor was [Mohammed Firdous Araoye](https://github.com/mohammedfirdouss), with 60 merged pull requests.

## What we shipped

### Releases

<ul class="release-timeline">
  <li><span class="rt-date">Apr 21–22</span><a class="rt-title" href="https://github.com/pipe-cd/piped-plugin-sdk-go/releases">Plugin SDK v0.3.1 and v0.3.2</a><span class="rt-tag">SDK</span><span class="rt-desc">Fixes for plugin authors</span></li>
  <li><span class="rt-date">May 13</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/v0.56.0">PipeCD v0.56.0</a><span class="rt-tag">PipeCD</span><span class="rt-desc">New <code>pipectl transfer</code> command, and you can now configure plan preview in piped</span></li>
  <li><span class="rt-date">May 28</span><a class="rt-title" href="https://github.com/pipe-cd/piped-plugin-sdk-go/releases/tag/v0.4.0">Plugin SDK v0.4.0</a><span class="rt-tag">SDK</span><span class="rt-desc">Plugins can report a status for each deploy target</span></li>
  <li><span class="rt-date">Jun 24</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/pkg%2Fapp%2Fpipedv1%2Fplugin%2Fecs%2Fv0.1.0">ECS plugin v0.1.0</a><span class="rt-tag">Plugin</span><span class="rt-desc">First release of the Amazon ECS plugin</span></li>
  <li><span class="rt-date">Jun 25</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/v0.57.0">PipeCD v0.57.0</a><span class="rt-tag">PipeCD</span><span class="rt-desc">Plan preview and better rollback for the multi-cluster plugin</span></li>
  <li><span class="rt-date">Aug 14</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/pkg%2Fapp%2Fpipedv1%2Fplugin%2Fkubernetes%2Fv0.4.0">Kubernetes plugin v0.4.0</a><span class="rt-tag">Plugin</span><span class="rt-desc">New release of the Kubernetes plugin</span></li>
  <li><span class="rt-date">Aug 23</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/v0.58.0">PipeCD v0.58.0</a><span class="rt-tag">PipeCD</span><span class="rt-desc">14 bug fixes, and the Helm chart is now called <code>controlplane</code></span></li>
  <li><span class="rt-date">Sep 9</span><a class="rt-title" href="https://github.com/pipe-cd/pipecd/releases/tag/pkg%2Fapp%2Fpipedv1%2Fplugin%2Fkubernetes_multicluster%2Fv0.1.0">Kubernetes multi-cluster plugin v0.1.0</a><span class="rt-tag">Plugin</span><span class="rt-desc">First release of the multi-cluster plugin, built during LFX</span></li>
</ul>

### Coming in the next release

Merged since v0.58.0:

- **ECS plugin:** works with the standard ECS deployment controller now ([#7533](https://github.com/pipe-cd/pipecd/pull/7533), [#7581](https://github.com/pipe-cd/pipecd/pull/7581)).
- **Multi-cluster plugin:** can use Helm charts from a chart repository or OCI registry ([#7465](https://github.com/pipe-cd/pipecd/pull/7465)). If one cluster fails, the others keep going ([#7495](https://github.com/pipe-cd/pipecd/pull/7495)).
- **Terraform plugin:** plan previews show colored diffs ([#7561](https://github.com/pipe-cd/pipecd/pull/7561)), and cancelling a stage now stops `terraform apply` ([#7440](https://github.com/pipe-cd/pipecd/pull/7440)).
- **Writing plugins:** `pipedev init` creates a new stage plugin for you ([#7623](https://github.com/pipe-cd/pipecd/pull/7623)).
- **CLI and API:** new `pipectl application enable` command ([#7040](https://github.com/pipe-cd/pipecd/pull/7040)) and a `ListPipeds` API ([#7583](https://github.com/pipe-cd/pipecd/pull/7583)).
- **Tracing:** a guide for tracing deployments with OpenTelemetry ([#7751](https://github.com/pipe-cd/pipecd/pull/7751)).
- **Security fixes** ([#7612](https://github.com/pipe-cd/pipecd/pull/7612), [#7425](https://github.com/pipe-cd/pipecd/pull/7425)).

### Docs and website

We merged more than 100 docs pull requests this year. The main ones:

- **A [plugin development tutorial](https://github.com/pipe-cd/pipecd/pull/7139)** in nine chapters, based on the Japanese [PipeCD plugin book](https://zenn.dev/warashi/books/try-and-learn-pipecd-plugin).
- **Full config references** for [piped](https://github.com/pipe-cd/pipecd/pull/6644) and [applications](https://github.com/pipe-cd/pipecd/pull/7022), and new pages for each v1 plugin.
- **New v1 examples** for Terraform, Kustomize, deployment chains, remote Helm charts and Script Run ([#7173](https://github.com/pipe-cd/pipecd/pull/7173)).
- **Website:** pipecd.dev moved to Netlify ([#6930](https://github.com/pipe-cd/pipecd/pull/6930)), loads faster ([#7041](https://github.com/pipe-cd/pipecd/pull/7041)) and has an accessibility check in CI ([#7709](https://github.com/pipe-cd/pipecd/pull/7709)).
- **10 blog posts**, including this one.

## LFX Mentorship

PipeCD joined all three terms of the [LFX Mentorship program](https://mentorship.lfx.linuxfoundation.org/) in 2026, with five projects. The mentors were [Shinnosuke Sawada-Dazai](https://github.com/Warashi), [Tran Cong Khanh](https://github.com/khanhtc1202), [Eeshaan Sawant](https://github.com/eeshaanSA), [Mohammed Firdous Araoye](https://github.com/mohammedfirdouss) and [Yash Israni](https://github.com/yashisrani).

| Term | Project | Mentee |
|---|---|---|
| Term 1 | [Amazon ECS plugin for pipedv1](https://github.com/pipe-cd/pipecd/issues/6443) | [Ngo Le Hoang](https://github.com/armistcxy) |
| Term 1 | [Kubernetes multi-cluster plugin](https://github.com/pipe-cd/pipecd/issues/6446) | [Mohammed Firdous Araoye](https://github.com/mohammedfirdouss) |
| Term 1 | [Community building, technical content and social media](https://github.com/pipe-cd/pipecd/issues/6441) | [Gloria Johnson](https://github.com/riahtgl) |
| Term 2 | [Plugin Development Book, docs and community growth](https://github.com/pipe-cd/pipecd/issues/6679) | [Rahul Shendre](https://github.com/rahulshendre) |
| Term 3 | [Headlamp plugin for PipeCD](https://github.com/pipe-cd/pipecd/issues/6706) | [Harshit Ghagre](https://github.com/harshitghagre) |

- **Ngo and Mohammed** both shipped their plugins and [became maintainers](https://github.com/pipe-cd/pipecd/pull/6888) in June. Mohammed also reviewed more pull requests than anyone else this year (277).
- **Rahul** turned a 22-chapter book into our 9-chapter plugin tutorial, and had 54 pull requests merged this year, the second most of anyone.
- **Harshit** built a PipeCD plugin for Headlamp, the Kubernetes dashboard, and wrote its [user guide](https://github.com/pipe-cd/pipecd/pull/7644).
- **Gloria** wrote about the [first 30 days as an LFX mentee](/blog/2026/04/08/my-first-30-days-as-an-lfx-mentee-with-pipecd/).

## Community

- **New maintainers:** [Eeshaan Sawant](https://github.com/eeshaanSA) became a maintainer in January ([#6462](https://github.com/pipe-cd/pipecd/pull/6462)). Ngo Le Hoang and Mohammed Firdous Araoye joined in June.
- **KubeCon Europe 2026:** in March, Khanh gave a lightning talk in Amsterdam about pipedv1 and its plugins, and we had a kiosk in the Project Pavilion.
- **KubeCon India 2026:** we had a PipeCD booth, and Eeshaan gave a talk on how PipeCD deploys to both infrastructure and workloads. Read the [recap post](/blog/2026/07/14/pipecd-at-kubecon-india-2026/).
- **Newcomers meetings:** on July 16 and August 6 we walked new people through PipeCD from the start ([recap](/blog/2026/08/16/pipecds-newcomers-meetings-july-16-august-6-2026/)). New contributors started going up from July, right after these meetings.
- **GitHub stars:** 163 new ones this year, up from 138 in 2025.
- **Contributing:** CONTRIBUTING.md now has [AI usage guidelines](https://github.com/pipe-cd/pipecd/pull/6815), and a [new workflow](https://github.com/pipe-cd/pipecd/pull/6569) thanks every contributor by name when their pull request is merged.

![The PipeCD team at the booth at KubeCon India 2026](/images/kubecon-india-2026-booth.png)

### Watch

- [PipeCDv1 Is Here! Leverage the Power of Plugin Architecture](https://youtu.be/hO3xdy2fiK4), Tran Cong Khanh at KubeCon Europe 2026
- [GitOps Without Boundaries: Deploy to Infrastructure and Workloads with PipeCD](https://youtu.be/HcOU5GPLBZQ), Eeshaan Sawant at KubeCon India 2026
- [Newcomers meeting, July 16, 2026](https://youtu.be/hBXkaWD9190)
- [Newcomers meeting, August 6, 2026](https://youtu.be/JhUGsf0bo4M)

## Thank you

**To the maintainers and reviewers.** Every pull request merged this year was reviewed first. That is 714 pull requests and 913 reviews. The people who reviewed the most were [Mohammed Firdous Araoye](https://github.com/mohammedfirdouss) (277 pull requests), [Tran Cong Khanh](https://github.com/khanhtc1202) (234), [Ngo Le Hoang](https://github.com/armistcxy) (117), [Shinnosuke Sawada-Dazai](https://github.com/Warashi) (101), [Rahul Shendre](https://github.com/rahulshendre) (65), [Eeshaan Sawant](https://github.com/eeshaanSA) (51) and [Ayush More](https://github.com/Ayushmore1214) (35).

**To the mentors and mentees** of all three LFX terms.

**To our adopters.** Thank you to [everyone who runs PipeCD](https://github.com/pipe-cd/pipecd/blob/master/ADOPTERS.md) and tells us how it goes. Using PipeCD too? Add your organization to the list.

**To the 114 people who opened an issue**, for the bug reports and ideas.

**To everyone who got a pull request merged in 2026.** Here are all 91 of you. The people closest to the center contributed the most. Click a photo to go to that person's GitHub profile.

Found yourself? Take a screenshot and share it on social media. You helped build PipeCD this year.

<div class="contributor-wheel" style="max-width:552px">
<div class="cw-center" aria-hidden="true" style="width:23.913%"><span class="cw-num">91</span><span class="cw-label">contributors<br>in 2026</span></div>
<ul class="cw-list" aria-label="The 91 people who got a pull request merged in 2026">
<li class="cw-avatar" style="left:50.000%;top:31.703%;width:7.609%"><a href="https://github.com/mohammedfirdouss" title="@mohammedfirdouss · 60 merged PRs" aria-label="@mohammedfirdouss, 60 merged PRs"><img src="https://avatars.githubusercontent.com/mohammedfirdouss?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:59.148%;top:34.154%;width:7.609%"><a href="https://github.com/rahulshendre" title="@rahulshendre · 54 merged PRs" aria-label="@rahulshendre, 54 merged PRs"><img src="https://avatars.githubusercontent.com/rahulshendre?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:65.846%;top:40.852%;width:7.609%"><a href="https://github.com/khanhtc1202" title="@khanhtc1202 · 50 merged PRs" aria-label="@khanhtc1202, 50 merged PRs"><img src="https://avatars.githubusercontent.com/khanhtc1202?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:68.297%;top:50.000%;width:7.609%"><a href="https://github.com/armistcxy" title="@armistcxy · 28 merged PRs" aria-label="@armistcxy, 28 merged PRs"><img src="https://avatars.githubusercontent.com/armistcxy?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:65.846%;top:59.148%;width:7.609%"><a href="https://github.com/Ayushmore1214" title="@Ayushmore1214 · 14 merged PRs" aria-label="@Ayushmore1214, 14 merged PRs"><img src="https://avatars.githubusercontent.com/Ayushmore1214?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:59.148%;top:65.846%;width:7.609%"><a href="https://github.com/Okabe-Junya" title="@Okabe-Junya · 13 merged PRs" aria-label="@Okabe-Junya, 13 merged PRs"><img src="https://avatars.githubusercontent.com/Okabe-Junya?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:68.297%;width:7.609%"><a href="https://github.com/caniszczyk" title="@caniszczyk · 11 merged PRs" aria-label="@caniszczyk, 11 merged PRs"><img src="https://avatars.githubusercontent.com/caniszczyk?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:40.852%;top:65.846%;width:7.609%"><a href="https://github.com/harshitghagre" title="@harshitghagre · 10 merged PRs" aria-label="@harshitghagre, 10 merged PRs"><img src="https://avatars.githubusercontent.com/harshitghagre?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:34.154%;top:59.149%;width:7.609%"><a href="https://github.com/vikash7485" title="@vikash7485 · 10 merged PRs" aria-label="@vikash7485, 10 merged PRs"><img src="https://avatars.githubusercontent.com/vikash7485?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:31.703%;top:50.000%;width:7.609%"><a href="https://github.com/itsnjstyle27" title="@itsnjstyle27 · 9 merged PRs" aria-label="@itsnjstyle27, 9 merged PRs"><img src="https://avatars.githubusercontent.com/itsnjstyle27?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:34.154%;top:40.852%;width:7.609%"><a href="https://github.com/Yashagarwal9798" title="@Yashagarwal9798 · 9 merged PRs" aria-label="@Yashagarwal9798, 9 merged PRs"><img src="https://avatars.githubusercontent.com/Yashagarwal9798?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:40.851%;top:34.154%;width:7.609%"><a href="https://github.com/eeshaanSA" title="@eeshaanSA · 8 merged PRs" aria-label="@eeshaanSA, 8 merged PRs"><img src="https://avatars.githubusercontent.com/eeshaanSA?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:22.645%;width:7.609%"><a href="https://github.com/harshrajdebug" title="@harshrajdebug · 8 merged PRs" aria-label="@harshrajdebug, 8 merged PRs"><img src="https://avatars.githubusercontent.com/harshrajdebug?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:59.356%;top:24.295%;width:7.609%"><a href="https://github.com/harshalsp07" title="@harshalsp07 · 7 merged PRs" aria-label="@harshalsp07, 7 merged PRs"><img src="https://avatars.githubusercontent.com/harshalsp07?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:67.583%;top:29.045%;width:7.609%"><a href="https://github.com/Norway-02" title="@Norway-02 · 6 merged PRs" aria-label="@Norway-02, 6 merged PRs"><img src="https://avatars.githubusercontent.com/Norway-02?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:73.690%;top:36.322%;width:7.609%"><a href="https://github.com/vanshika2720" title="@vanshika2720 · 6 merged PRs" aria-label="@vanshika2720, 6 merged PRs"><img src="https://avatars.githubusercontent.com/vanshika2720?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:76.939%;top:45.250%;width:7.609%"><a href="https://github.com/Warashi" title="@Warashi · 6 merged PRs" aria-label="@Warashi, 6 merged PRs"><img src="https://avatars.githubusercontent.com/Warashi?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:76.939%;top:54.750%;width:7.609%"><a href="https://github.com/Ahmad-Faraj" title="@Ahmad-Faraj · 5 merged PRs" aria-label="@Ahmad-Faraj, 5 merged PRs"><img src="https://avatars.githubusercontent.com/Ahmad-Faraj?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:73.690%;top:63.677%;width:7.609%"><a href="https://github.com/antedotee" title="@antedotee · 5 merged PRs" aria-label="@antedotee, 5 merged PRs"><img src="https://avatars.githubusercontent.com/antedotee?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:67.583%;top:70.955%;width:7.609%"><a href="https://github.com/Atharva-Ramawat" title="@Atharva-Ramawat · 5 merged PRs" aria-label="@Atharva-Ramawat, 5 merged PRs"><img src="https://avatars.githubusercontent.com/Atharva-Ramawat?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:59.356%;top:75.705%;width:7.609%"><a href="https://github.com/rawadhossain" title="@rawadhossain · 4 merged PRs" aria-label="@rawadhossain, 4 merged PRs"><img src="https://avatars.githubusercontent.com/rawadhossain?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:77.355%;width:7.609%"><a href="https://github.com/skmahe1077" title="@skmahe1077 · 4 merged PRs" aria-label="@skmahe1077, 4 merged PRs"><img src="https://avatars.githubusercontent.com/skmahe1077?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:40.644%;top:75.705%;width:7.609%"><a href="https://github.com/srinivasr" title="@srinivasr · 4 merged PRs" aria-label="@srinivasr, 4 merged PRs"><img src="https://avatars.githubusercontent.com/srinivasr?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:32.417%;top:70.955%;width:7.609%"><a href="https://github.com/Vishakha7-Kumari" title="@Vishakha7-Kumari · 4 merged PRs" aria-label="@Vishakha7-Kumari, 4 merged PRs"><img src="https://avatars.githubusercontent.com/Vishakha7-Kumari?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:26.310%;top:63.678%;width:7.609%"><a href="https://github.com/bhavishyajain545" title="@bhavishyajain545 · 3 merged PRs" aria-label="@bhavishyajain545, 3 merged PRs"><img src="https://avatars.githubusercontent.com/bhavishyajain545?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:23.061%;top:54.750%;width:7.609%"><a href="https://github.com/nthapa000" title="@nthapa000 · 3 merged PRs" aria-label="@nthapa000, 3 merged PRs"><img src="https://avatars.githubusercontent.com/nthapa000?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:23.061%;top:45.250%;width:7.609%"><a href="https://github.com/ObaidAbdullah16" title="@ObaidAbdullah16 · 3 merged PRs" aria-label="@ObaidAbdullah16, 3 merged PRs"><img src="https://avatars.githubusercontent.com/ObaidAbdullah16?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:26.310%;top:36.323%;width:7.609%"><a href="https://github.com/riahtgl" title="@riahtgl · 3 merged PRs" aria-label="@riahtgl, 3 merged PRs"><img src="https://avatars.githubusercontent.com/riahtgl?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:32.417%;top:29.045%;width:7.609%"><a href="https://github.com/shivansh-gohem" title="@shivansh-gohem · 3 merged PRs" aria-label="@shivansh-gohem, 3 merged PRs"><img src="https://avatars.githubusercontent.com/shivansh-gohem?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:40.644%;top:24.295%;width:7.609%"><a href="https://github.com/thisisvaishnav" title="@thisisvaishnav · 3 merged PRs" aria-label="@thisisvaishnav, 3 merged PRs"><img src="https://avatars.githubusercontent.com/thisisvaishnav?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:13.587%;width:7.609%"><a href="https://github.com/vipulpandey21" title="@vipulpandey21 · 3 merged PRs" aria-label="@vipulpandey21, 3 merged PRs"><img src="https://avatars.githubusercontent.com/vipulpandey21?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:58.397%;top:14.569%;width:7.609%"><a href="https://github.com/anubhavsingh2106" title="@anubhavsingh2106 · 2 merged PRs" aria-label="@anubhavsingh2106, 2 merged PRs"><img src="https://avatars.githubusercontent.com/anubhavsingh2106?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:66.342%;top:17.460%;width:7.609%"><a href="https://github.com/bhumikadangayach" title="@bhumikadangayach · 2 merged PRs" aria-label="@bhumikadangayach, 2 merged PRs"><img src="https://avatars.githubusercontent.com/bhumikadangayach?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:73.406%;top:22.106%;width:7.609%"><a href="https://github.com/DevanshXerc90" title="@DevanshXerc90 · 2 merged PRs" aria-label="@DevanshXerc90, 2 merged PRs"><img src="https://avatars.githubusercontent.com/DevanshXerc90?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:79.208%;top:28.256%;width:7.609%"><a href="https://github.com/Dhirenderchoudhary" title="@Dhirenderchoudhary · 2 merged PRs" aria-label="@Dhirenderchoudhary, 2 merged PRs"><img src="https://avatars.githubusercontent.com/Dhirenderchoudhary?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:83.435%;top:35.578%;width:7.609%"><a href="https://github.com/Goyamjain06" title="@Goyamjain06 · 2 merged PRs" aria-label="@Goyamjain06, 2 merged PRs"><img src="https://avatars.githubusercontent.com/Goyamjain06?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:85.860%;top:43.677%;width:7.609%"><a href="https://github.com/Hrushikesh-ramilla" title="@Hrushikesh-ramilla · 2 merged PRs" aria-label="@Hrushikesh-ramilla, 2 merged PRs"><img src="https://avatars.githubusercontent.com/Hrushikesh-ramilla?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:86.351%;top:52.117%;width:7.609%"><a href="https://github.com/JbravoI" title="@JbravoI · 2 merged PRs" aria-label="@JbravoI, 2 merged PRs"><img src="https://avatars.githubusercontent.com/JbravoI?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:84.883%;top:60.443%;width:7.609%"><span title="Oindrila Khan · 2 merged PRs"><img src="https://avatars.githubusercontent.com/oindrilakha12-ui?s=96" alt="Oindrila Khan, 2 merged PRs" loading="lazy" width="42" height="42"></span></li>
<li class="cw-avatar" style="left:81.535%;top:68.206%;width:7.609%"><a href="https://github.com/PranjalManhgaye" title="@PranjalManhgaye · 2 merged PRs" aria-label="@PranjalManhgaye, 2 merged PRs"><img src="https://avatars.githubusercontent.com/PranjalManhgaye?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:76.486%;top:74.988%;width:7.609%"><a href="https://github.com/SinghAman21" title="@SinghAman21 · 2 merged PRs" aria-label="@SinghAman21, 2 merged PRs"><img src="https://avatars.githubusercontent.com/SinghAman21?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:70.009%;top:80.423%;width:7.609%"><a href="https://github.com/theycallmeaabie" title="@theycallmeaabie · 2 merged PRs" aria-label="@theycallmeaabie, 2 merged PRs"><img src="https://avatars.githubusercontent.com/theycallmeaabie?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:62.454%;top:84.217%;width:7.609%"><a href="https://github.com/vedantlavale" title="@vedantlavale · 2 merged PRs" aria-label="@vedantlavale, 2 merged PRs"><img src="https://avatars.githubusercontent.com/vedantlavale?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:54.227%;top:86.167%;width:7.609%"><a href="https://github.com/veyron-kairo" title="@veyron-kairo · 2 merged PRs" aria-label="@veyron-kairo, 2 merged PRs"><img src="https://avatars.githubusercontent.com/veyron-kairo?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:45.773%;top:86.167%;width:7.609%"><a href="https://github.com/adityashekhawat1999" title="@adityashekhawat1999 · 1 merged PR" aria-label="@adityashekhawat1999, 1 merged PR"><img src="https://avatars.githubusercontent.com/adityashekhawat1999?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:37.546%;top:84.217%;width:7.609%"><a href="https://github.com/Ansita20" title="@Ansita20 · 1 merged PR" aria-label="@Ansita20, 1 merged PR"><img src="https://avatars.githubusercontent.com/Ansita20?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:29.991%;top:80.423%;width:7.609%"><a href="https://github.com/Apolo151" title="@Apolo151 · 1 merged PR" aria-label="@Apolo151, 1 merged PR"><img src="https://avatars.githubusercontent.com/Apolo151?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:23.514%;top:74.988%;width:7.609%"><a href="https://github.com/Ari1009" title="@Ari1009 · 1 merged PR" aria-label="@Ari1009, 1 merged PR"><img src="https://avatars.githubusercontent.com/Ari1009?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:18.465%;top:68.207%;width:7.609%"><a href="https://github.com/ayushsarode" title="@ayushsarode · 1 merged PR" aria-label="@ayushsarode, 1 merged PR"><img src="https://avatars.githubusercontent.com/ayushsarode?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:15.117%;top:60.443%;width:7.609%"><a href="https://github.com/bernalalexis-try" title="@bernalalexis-try · 1 merged PR" aria-label="@bernalalexis-try, 1 merged PR"><img src="https://avatars.githubusercontent.com/bernalalexis-try?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:13.649%;top:52.117%;width:7.609%"><a href="https://github.com/bitflicker64" title="@bitflicker64 · 1 merged PR" aria-label="@bitflicker64, 1 merged PR"><img src="https://avatars.githubusercontent.com/bitflicker64?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:14.140%;top:43.677%;width:7.609%"><a href="https://github.com/cheese-cakee" title="@cheese-cakee · 1 merged PR" aria-label="@cheese-cakee, 1 merged PR"><img src="https://avatars.githubusercontent.com/cheese-cakee?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:16.565%;top:35.578%;width:7.609%"><a href="https://github.com/clubanderson" title="@clubanderson · 1 merged PR" aria-label="@clubanderson, 1 merged PR"><img src="https://avatars.githubusercontent.com/clubanderson?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:20.792%;top:28.256%;width:7.609%"><a href="https://github.com/CodeWith-sakib" title="@CodeWith-sakib · 1 merged PR" aria-label="@CodeWith-sakib, 1 merged PR"><img src="https://avatars.githubusercontent.com/CodeWith-sakib?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:26.594%;top:22.106%;width:7.609%"><a href="https://github.com/Daksha1611" title="@Daksha1611 · 1 merged PR" aria-label="@Daksha1611, 1 merged PR"><img src="https://avatars.githubusercontent.com/Daksha1611?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:33.658%;top:17.460%;width:7.609%"><a href="https://github.com/DCchoudhury15" title="@DCchoudhury15 · 1 merged PR" aria-label="@DCchoudhury15, 1 merged PR"><img src="https://avatars.githubusercontent.com/DCchoudhury15?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:41.603%;top:14.569%;width:7.609%"><a href="https://github.com/e-esakman" title="@e-esakman · 1 merged PR" aria-label="@e-esakman, 1 merged PR"><img src="https://avatars.githubusercontent.com/e-esakman?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:4.529%;width:7.609%"><a href="https://github.com/faizanfirdousi" title="@faizanfirdousi · 1 merged PR" aria-label="@faizanfirdousi, 1 merged PR"><img src="https://avatars.githubusercontent.com/faizanfirdousi?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:58.355%;top:5.303%;width:7.609%"><a href="https://github.com/ffjlabo" title="@ffjlabo · 1 merged PR" aria-label="@ffjlabo, 1 merged PR"><img src="https://avatars.githubusercontent.com/ffjlabo?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:66.426%;top:7.600%;width:7.609%"><a href="https://github.com/FirePheonix" title="@FirePheonix · 1 merged PR" aria-label="@FirePheonix, 1 merged PR"><img src="https://avatars.githubusercontent.com/FirePheonix?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:73.937%;top:11.340%;width:7.609%"><a href="https://github.com/Goldloli" title="@Goldloli · 1 merged PR" aria-label="@Goldloli, 1 merged PR"><img src="https://avatars.githubusercontent.com/Goldloli?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:80.634%;top:16.397%;width:7.609%"><a href="https://github.com/Goutham-Annem" title="@Goutham-Annem · 1 merged PR" aria-label="@Goutham-Annem, 1 merged PR"><img src="https://avatars.githubusercontent.com/Goutham-Annem?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:86.287%;top:22.598%;width:7.609%"><a href="https://github.com/haranishi" title="@haranishi · 1 merged PR" aria-label="@haranishi, 1 merged PR"><img src="https://avatars.githubusercontent.com/haranishi?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:90.704%;top:29.732%;width:7.609%"><a href="https://github.com/Kayd-06" title="@Kayd-06 · 1 merged PR" aria-label="@Kayd-06, 1 merged PR"><img src="https://avatars.githubusercontent.com/Kayd-06?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:93.735%;top:37.556%;width:7.609%"><a href="https://github.com/kishoredurai" title="@kishoredurai · 1 merged PR" aria-label="@kishoredurai, 1 merged PR"><img src="https://avatars.githubusercontent.com/kishoredurai?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:95.277%;top:45.804%;width:7.609%"><a href="https://github.com/LAKSHYAMEWARA0025" title="@LAKSHYAMEWARA0025 · 1 merged PR" aria-label="@LAKSHYAMEWARA0025, 1 merged PR"><img src="https://avatars.githubusercontent.com/LAKSHYAMEWARA0025?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:95.277%;top:54.196%;width:7.609%"><a href="https://github.com/maheshrijal" title="@maheshrijal · 1 merged PR" aria-label="@maheshrijal, 1 merged PR"><img src="https://avatars.githubusercontent.com/maheshrijal?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:93.735%;top:62.444%;width:7.609%"><a href="https://github.com/majiayu000" title="@majiayu000 · 1 merged PR" aria-label="@majiayu000, 1 merged PR"><img src="https://avatars.githubusercontent.com/majiayu000?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:90.704%;top:70.268%;width:7.609%"><a href="https://github.com/Meetjain1" title="@Meetjain1 · 1 merged PR" aria-label="@Meetjain1, 1 merged PR"><img src="https://avatars.githubusercontent.com/Meetjain1?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:86.287%;top:77.402%;width:7.609%"><a href="https://github.com/mvanhorn" title="@mvanhorn · 1 merged PR" aria-label="@mvanhorn, 1 merged PR"><img src="https://avatars.githubusercontent.com/mvanhorn?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:80.634%;top:83.603%;width:7.609%"><a href="https://github.com/nancy6547" title="@nancy6547 · 1 merged PR" aria-label="@nancy6547, 1 merged PR"><img src="https://avatars.githubusercontent.com/nancy6547?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:73.937%;top:88.660%;width:7.609%"><a href="https://github.com/neo0007777" title="@neo0007777 · 1 merged PR" aria-label="@neo0007777, 1 merged PR"><img src="https://avatars.githubusercontent.com/neo0007777?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:66.426%;top:92.400%;width:7.609%"><a href="https://github.com/NerfedAce" title="@NerfedAce · 1 merged PR" aria-label="@NerfedAce, 1 merged PR"><img src="https://avatars.githubusercontent.com/NerfedAce?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:58.355%;top:94.697%;width:7.609%"><a href="https://github.com/omlahore" title="@omlahore · 1 merged PR" aria-label="@omlahore, 1 merged PR"><img src="https://avatars.githubusercontent.com/omlahore?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:50.000%;top:95.471%;width:7.609%"><a href="https://github.com/parthtiw710" title="@parthtiw710 · 1 merged PR" aria-label="@parthtiw710, 1 merged PR"><img src="https://avatars.githubusercontent.com/parthtiw710?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:41.645%;top:94.697%;width:7.609%"><a href="https://github.com/pujitha24" title="@pujitha24 · 1 merged PR" aria-label="@pujitha24, 1 merged PR"><img src="https://avatars.githubusercontent.com/pujitha24?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:33.574%;top:92.400%;width:7.609%"><a href="https://github.com/riaankleinhans" title="@riaankleinhans · 1 merged PR" aria-label="@riaankleinhans, 1 merged PR"><img src="https://avatars.githubusercontent.com/riaankleinhans?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:26.063%;top:88.660%;width:7.609%"><a href="https://github.com/rootp1" title="@rootp1 · 1 merged PR" aria-label="@rootp1, 1 merged PR"><img src="https://avatars.githubusercontent.com/rootp1?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:19.366%;top:83.603%;width:7.609%"><a href="https://github.com/SaharshBhatnagar" title="@SaharshBhatnagar · 1 merged PR" aria-label="@SaharshBhatnagar, 1 merged PR"><img src="https://avatars.githubusercontent.com/SaharshBhatnagar?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:13.713%;top:77.402%;width:7.609%"><a href="https://github.com/somaz94" title="@somaz94 · 1 merged PR" aria-label="@somaz94, 1 merged PR"><img src="https://avatars.githubusercontent.com/somaz94?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:9.296%;top:70.268%;width:7.609%"><a href="https://github.com/t-kikuc" title="@t-kikuc · 1 merged PR" aria-label="@t-kikuc, 1 merged PR"><img src="https://avatars.githubusercontent.com/t-kikuc?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:6.265%;top:62.444%;width:7.609%"><a href="https://github.com/tanupriyasingh1" title="@tanupriyasingh1 · 1 merged PR" aria-label="@tanupriyasingh1, 1 merged PR"><img src="https://avatars.githubusercontent.com/tanupriyasingh1?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:4.723%;top:54.196%;width:7.609%"><a href="https://github.com/TheRealShek" title="@TheRealShek · 1 merged PR" aria-label="@TheRealShek, 1 merged PR"><img src="https://avatars.githubusercontent.com/TheRealShek?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:4.723%;top:45.804%;width:7.609%"><a href="https://github.com/thisisobate" title="@thisisobate · 1 merged PR" aria-label="@thisisobate, 1 merged PR"><img src="https://avatars.githubusercontent.com/thisisobate?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:6.265%;top:37.556%;width:7.609%"><a href="https://github.com/Ujjwal-Gowda" title="@Ujjwal-Gowda · 1 merged PR" aria-label="@Ujjwal-Gowda, 1 merged PR"><img src="https://avatars.githubusercontent.com/Ujjwal-Gowda?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:9.296%;top:29.732%;width:7.609%"><a href="https://github.com/utk4rshcodes" title="@utk4rshcodes · 1 merged PR" aria-label="@utk4rshcodes, 1 merged PR"><img src="https://avatars.githubusercontent.com/utk4rshcodes?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:13.713%;top:22.598%;width:7.609%"><a href="https://github.com/vidhumahajan" title="@vidhumahajan · 1 merged PR" aria-label="@vidhumahajan, 1 merged PR"><img src="https://avatars.githubusercontent.com/vidhumahajan?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:19.366%;top:16.397%;width:7.609%"><a href="https://github.com/vishnukothakapu" title="@vishnukothakapu · 1 merged PR" aria-label="@vishnukothakapu, 1 merged PR"><img src="https://avatars.githubusercontent.com/vishnukothakapu?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:26.063%;top:11.340%;width:7.609%"><a href="https://github.com/wangyusheng1985" title="@wangyusheng1985 · 1 merged PR" aria-label="@wangyusheng1985, 1 merged PR"><img src="https://avatars.githubusercontent.com/wangyusheng1985?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:33.574%;top:7.600%;width:7.609%"><a href="https://github.com/ZaheerAhmadDev" title="@ZaheerAhmadDev · 1 merged PR" aria-label="@ZaheerAhmadDev, 1 merged PR"><img src="https://avatars.githubusercontent.com/ZaheerAhmadDev?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
<li class="cw-avatar" style="left:41.645%;top:5.303%;width:7.609%"><a href="https://github.com/zyzzmohit" title="@zyzzmohit · 1 merged PR" aria-label="@zyzzmohit, 1 merged PR"><img src="https://avatars.githubusercontent.com/zyzzmohit?s=96" alt="" loading="lazy" width="42" height="42"></a></li>
</ul>
</div>

## What's next in 2027

- **More v1 plugins:** an [AWS Lambda plugin](https://github.com/pipe-cd/pipecd/issues/7721) and more work on the [Cloud Run plugin](https://github.com/pipe-cd/pipecd/issues/7731).
- **Better testing and tracing for plugins:** [end-to-end tests in CI](https://github.com/pipe-cd/pipecd/issues/7784), and [tracing inside plugins](https://github.com/pipe-cd/pipecd/issues/7752) so you can see where a deployment spends its time.
- **More help for contributors:** a [contributor ladder](https://github.com/pipe-cd/pipecd/issues/6548), a [GOVERNANCE.md](https://github.com/pipe-cd/pipecd/issues/7436) and a proper [Community page](https://github.com/pipe-cd/pipecd/issues/7789) on the website. Most of all, we want more reviewers, so pull requests get merged faster.

## Join us

Anyone can join, including people new to open source:

- Say hi in [`#pipecd`](https://cloud-native.slack.com/archives/C01B27F9T0X) on the [CNCF Slack](https://slack.cncf.io).
- Pick up a [`good first issue`](https://github.com/pipe-cd/pipecd/issues?q=is%3Aopen+is%3Aissue+label%3A%22good+first+issue%22).
- Come to a [community meeting](https://bit.ly/pipecd-mtg-notes) and tell us what you are deploying.
- Follow us on [X](https://x.com/pipecd_dev), [LinkedIn](https://www.linkedin.com/company/pipecd/) and [YouTube](https://www.youtube.com/@pipe-cd).

See you in 2027!
