/**
 * Copyright (c) 2025, WSO2 LLC. (https://www.wso2.com) All Rights Reserved.
 *
 * WSO2 LLC. licenses this file to you under the Apache License,
 * Version 2.0 (the "License"); you may not use this file except
 * in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing,
 * software distributed under the License is distributed on an
 * "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
 * KIND, either express or implied. See the License for the
 * specific language governing permissions and limitations
 * under the License.
 */

import { ArazzoDefinition, ArazzoWorkflow, StepObject, SuccessActionObject, FailureActionObject, ReusableObject } from '@wso2/arazzo-designer-core';
import { FlowNode, ViewState } from '../utils/types';
import { resolveReference } from '../utils/referenceUtils';

/**
 * InitVisitor V2: Optimized workflow tree builder for vertical layout.
 * 
 * Key Changes from V1:
 * 1. NO Implicit End Nodes: If onFailure is undefined, leave failureNode as undefined
 * 2. Condition Node Optimization: Only create condition nodes when >1 paths exist
 * 3. Single-path optimization: Directly attach the single target as child
 */
export class InitVisitor_v2 {
    private stepNodeMap: Map<string, FlowNode> = new Map();
    private allNodes: Set<FlowNode> = new Set();
    private definition?: ArazzoDefinition;

    constructor(definition?: ArazzoDefinition) {
        this.definition = definition;
    }

    public buildTree(workflow: ArazzoWorkflow): FlowNode {
        // Pass 1: Initialize all STEP nodes
        workflow.steps.forEach((step: StepObject) => {
            const node = this.createNode(step.stepId, 'STEP', step.stepId, step);
            this.stepNodeMap.set(step.stepId, node);
        });

        // Create Virtual Start Node
        const startNode = this.createNode('virtual_start', 'START', 'Start');
        if (workflow.steps.length > 0) {
            const firstStep = this.stepNodeMap.get(workflow.steps[0].stepId);
            if (firstStep) {
                startNode.children.push(firstStep);
            }
        } else {
            // Empty workflow
            startNode.children.push(this.createNode('virtual_end_empty', 'END', 'End'));
        }

        // Pass 2: Link Nodes with optimized logic
        workflow.steps.forEach((step: StepObject, index: number) => {
            const currentNode = this.stepNodeMap.get(step.stepId)!;     //the flowNode corresponding to the current step. 
            // --- SUCCESS PATH HANDLING ---
            if (step.onSuccess && step.onSuccess.length > 0) {
                const { targets: successTargets, labels: successLabels } = this.resolveTargets(step.onSuccess, step.stepId, 'success');

                // When every success action has criteria, none of them may match. The run then carries
                // on to the next step (or finishes after the last one), so that is one more branch.
                const fallback = this.successFallback(step.onSuccess, workflow, index, successTargets);
                if (fallback) {
                    successTargets.push(fallback);
                    successLabels.push('otherwise');
                }

                if (successTargets.length === 1) {
                    // OPTIMIZATION: Single target - attach directly (no condition node)
                    currentNode.children.push(successTargets[0]);
                } else if (successTargets.length > 1) {
                    // Multiple targets - create condition node
                    const conditionNode = this.createNode(
                        `cond_success_${step.stepId}`, 
                        'CONDITION', 
                        'Success', 
                        { count: successTargets.length, onSuccess: step.onSuccess, branchLabels: successLabels }
                    );
                    currentNode.children.push(conditionNode);
                    conditionNode.branches = successTargets.map(target => [target]);        //an array of arrays. but we only use 1 element in each inside array
                }
                // If no valid targets (shouldn't happen), fall through to default
            } else {
                // NO onSuccess defined - Default Fallthrough
                const nextStep = workflow.steps[index + 1];
                if (nextStep) {
                    const nextNode = this.stepNodeMap.get(nextStep.stepId);
                    if (nextNode) {
                        currentNode.children.push(nextNode);
                    }
                } else {
                    // Last step with no onSuccess - add implicit end
                    currentNode.children.push(this.createNode(`end_default_${step.stepId}`, 'END', 'End'));
                }
            }

            // --- FAILURE PATH HANDLING ---
            if (step.onFailure && step.onFailure.length > 0) {
                const { targets: failureTargets, labels: failureLabels } = this.resolveTargets(step.onFailure, step.stepId, 'failure');        //resolve the failure targets into FlowNodes

                if (failureTargets.length === 1) {
                    // OPTIMIZATION: Single target - attach directly (no condition node)
                    currentNode.failureNode = failureTargets[0];
                } else if (failureTargets.length > 1) {
                    // Multiple targets - create condition node
                    const failCond = this.createNode(
                        `cond_fail_${step.stepId}`, 
                        'CONDITION', 
                        'On Failure', 
                        { count: failureTargets.length, onFailure: step.onFailure, branchLabels: failureLabels }
                    );
                    currentNode.failureNode = failCond;
                    failCond.branches = failureTargets.map(target => [target]);
                }
            }
            // V2 CHANGE: NO implicit End node when onFailure is undefined/empty
            // Leave failureNode as undefined to represent "no explicit failure handling"
        });

        // Log the built root FlowNode for debugging/inspection
        console.log('[InitVisitor_v2] Built root FlowNode:', startNode);
        return startNode;
    }

    /**
     * Resolve a list of action objects into FlowNode targets.
     * Handles: goto, end, retry, and reference actions.
     * Also returns each target's label (its action's name). The targets are reordered (goto, retry,
     * end), so a label must travel with its target rather than be looked up by position later.
     */
    private resolveTargets(
        actions: (SuccessActionObject | FailureActionObject | ReusableObject)[],    //an array of successAction objects. passed as step.onSuccess or step.onFailure
        currentStepId: string,
        pathType: 'success' | 'failure'
    ): { targets: FlowNode[]; labels: string[] } {
        const targets: FlowNode[] = [];
        const labels: string[] = [];

        // First, resolve any references to get the actual action objects
        const resolvedActions = actions.map((action: any) => {
            if (action.reference) {
                const resolved = resolveReference(action.reference, this.definition);
                return resolved || action; // Fallback to original if resolution fails
            }
            return action;
        });

        // Separate and order: goto/retry first, then end
        const gotoActions = resolvedActions.filter((a: any) => a.type === 'goto');
        const retryActions = resolvedActions.filter((a: any) => a.type === 'retry');
        const endActions = resolvedActions.filter((a: any) => a.type === 'end');

        const orderedActions = [...gotoActions, ...retryActions, ...endActions];

        orderedActions.forEach((action: any, index: number) => {
            // Every action here adds exactly one target below, so this label lines up with it.
            labels.push(action.name || `Branch ${index + 1}`);

            // Handle 'goto' action
            if (action.type === 'goto') {
                // A goto to another workflow hands the run over to it. Draw that workflow the way a
                // step that runs a workflow is drawn: the Arazzo logo, and a panel button to open it.
                if (!action.stepId && action.workflowId) {
                    targets.push(this.createNode(
                        `goto_workflow_${pathType}_${currentStepId}_${index}`,
                        'STEP',
                        action.workflowId,
                        {
                            workflowId: action.workflowId,
                            gotoWorkflow: true,
                            description: action.name
                                ? `The '${action.name}' action hands the run over to this workflow.`
                                : 'A goto action hands the run over to this workflow.',
                        }
                    ));
                    return;
                }
                const targetId = action.stepId || action.name;
                if (targetId && this.stepNodeMap.has(targetId)) {
                    targets.push(this.stepNodeMap.get(targetId)!);      //no need to create flowNodes for steps as  all the steps are made into flownodes at the top of the file when creating the step NodemMap
                } else {
                    targets.push(this.createNode(
                        `missing_${targetId}`, 
                        'END', 
                        `Missing: ${targetId}`
                    ));
                }
                return;
            }

            // Handle 'retry' action
            if (action.type === 'retry') {
                const targetId = action.stepId || currentStepId; // Default to self-retry
                targets.push(this.createNode(
                    `retry_${pathType}_${currentStepId}_${index}`, 
                    'RETRY', 
                    'Retry', 
                    { gotoNodeId: targetId, gotoLabel: targetId }
                ));
                return;
            }

            // Handle 'end' action
            if (action.type === 'end') {        // this is the type defined in the arazzo extension for the end action.
                targets.push(this.createNode(
                    `end_${pathType}_${currentStepId}_${index}`, 
                    'END', 
                    pathType === 'failure' ? 'Fail End' : 'End'
                ));
                return;
            }
        });

        return { targets, labels };
    }

    /**
     * The branch a run takes when the step succeeds but none of its success actions match.
     *
     * The runner checks the actions in order and takes the first whose criteria hold, and an action
     * with no criteria always holds. So only when EVERY action has criteria can none of them match,
     * and then the run continues with the next step, or finishes after the last one.
     * Returns undefined when that cannot happen or the branch is already drawn.
     */
    private successFallback(
        actions: (SuccessActionObject | ReusableObject)[],
        workflow: ArazzoWorkflow,
        index: number,
        targets: FlowNode[]
    ): FlowNode | undefined {
        const alwaysMatches = actions.some((action: any) => {
            const resolved: any = action.reference ? resolveReference(action.reference, this.definition) : action;
            // Only a goto or an end is taken; anything else, or a reference that cannot be resolved,
            // is never taken, so it cannot stop the run from moving on.
            const taken = resolved && (resolved.type === 'goto' || resolved.type === 'end');
            return taken && !(Array.isArray(resolved.criteria) && resolved.criteria.length > 0);
        });
        if (alwaysMatches) {
            return undefined;
        }

        const nextStep = workflow.steps[index + 1];
        if (nextStep) {
            const nextNode = this.stepNodeMap.get(nextStep.stepId);
            return nextNode && !targets.includes(nextNode) ? nextNode : undefined;
        }
        // The last step: the run just finishes, which an end action already shows.
        if (targets.some(target => target.id.startsWith('end_'))) {
            return undefined;
        }
        return this.createNode(`end_default_${workflow.steps[index].stepId}`, 'END', 'End');
    }

    private createNode(id: string, type: any, label: string, data?: any): FlowNode {        //this creats a flownode object for a given step
        const node: FlowNode = {
            id, 
            type, 
            label, 
            data,
            children: [],
            viewState: {
                x: 0, y: 0, w: 0, h: 0,
                subtreeW: 0, subtreeH: 0,
                //containerW: 0, containerH: 0,
                topH: 0, bottomH: 0
            },
            isMainSpine: false
        };
        this.allNodes.add(node);
        return node;
    }


    public getAllNodes(): FlowNode[] {
        return Array.from(this.allNodes);
    }
}
