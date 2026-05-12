# ProgPow Alogorithm Conversion
The replacement of ethhash alogrithm with ProgPow implementation. 

## Notes on Repository Structure

Please note that the [`go-egem-1.0.3-syrius`](https://github.com/TeamEGEM/go-egem/releases) repository is itself a standalone project. This is why it includes supporting files such as `.gitignore`, `.dockerignore`, and others.

In my opinion, this folder should be treated as the **main root directory** once all testing is completed. Ideally, it would be even better to consider it as the main directory **during the test chain setup phase**.

## Additional Dependencies

The repository for [ProgPOW](https://github.com/ifdefelse/ProgPOW) has **not** been included in this workspace intentionally. You can download it separately if needed to gain a better understanding or for integration purposes.


## Documents Guideline
1) [Plan.md](plan.md) -- original document coming from Rainar
2) [STATUS.md](STATUS.md) -- kind of progress tracking against Plan.md
3) [PLAN_EXECUTION.md](PLAN_EXECUTION.md) --  This file maps every item in `plan.md` to exactly what was implemented, where, and the current status.
4) [CPP_SOURCE_MAPPING.md](CPP_SOURCE_MAPPING.md) -- A file that explains how the C++ (.cpp) was transformed to Go (.go) files.
5) [INTEGRATION.md](INTEGRATION.md) -- Description of each HOW each created .go file is linked/integrated with existing code so to replace the previous algorithm.
6) [TESTING_AND_BUILD.md](TESTING_AND_BUILD.md) -- Build guidelines along with some testing instructions. 


... Readme needs to be updated accordingly. 