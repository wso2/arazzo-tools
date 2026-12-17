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

// The styled components used by WorkflowView.tsx.

import styled from "@emotion/styled";
import { Button } from "@wso2/ui-toolkit";
import { Controls } from '@xyflow/react';

export const DataValue = styled.div`
    font-size: 12px;
    color: var(--vscode-descriptionForeground);
    padding: 8px;
    background-color: var(--vscode-textBlockQuote-background);
    border-radius: 4px;
    font-family: var(--vscode-editor-font-family);
    white-space: pre-wrap;
    word-break: break-word;
`;

export const StyledButton = styled(Button)`
    border-radius: 5px;
`;

export const ThemedControls = styled(Controls)`
    --xy-controls-button-background-color: var(--vscode-editorWidget-background);
    --xy-controls-button-background-color-hover: var(--vscode-list-hoverBackground);
    --xy-controls-button-color: var(--vscode-editorWidget-foreground);
    --xy-controls-button-color-hover: var(--vscode-editorWidget-foreground);
    --xy-controls-button-border-color: var(--vscode-editorWidget-border);
    --xy-controls-box-shadow: 0 0 2px 1px var(--vscode-widget-shadow);
`;

// A small button floating on the canvas, styled like the zoom controls above.
export const CanvasButton = styled.button`
    padding: 4px 10px;
    font-family: var(--vscode-font-family);
    font-size: 12px;
    color: var(--vscode-editorWidget-foreground);
    background-color: var(--vscode-editorWidget-background);
    border: 1px solid var(--vscode-editorWidget-border, rgba(128, 128, 128, 0.35));
    border-radius: 4px;
    box-shadow: 0 0 2px 1px var(--vscode-widget-shadow);
    cursor: pointer;
    &:hover {
        background-color: var(--vscode-list-hoverBackground);
    }
    &:focus-visible {
        outline: 1px solid var(--vscode-focusBorder);
        outline-offset: 1px;
    }
`;

export const LoaderContainer = styled.div`
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: center;
    height: 100vh;
    width: 100%;
    background-color: var(--vscode-editor-background);
`;

export const Spinner = styled.div`
    width: 50px;
    height: 50px;
    border: 4px solid var(--vscode-editor-foreground);
    border-top-color: transparent;
    border-radius: 50%;
    animation: spin 1s linear infinite;

    @keyframes spin {
        to { transform: rotate(360deg); }
    }
`;

export const LoaderText = styled.div`
    margin-top: 20px;
    color: var(--vscode-editor-foreground);
    font-family: var(--vscode-font-family);
    font-size: 14px;
`;
