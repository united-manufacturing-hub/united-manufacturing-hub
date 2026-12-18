// Copyright 2025 UMH Systems GmbH
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package actions contains implementations of the Action interface that retrieve
// data model configurations from the UMH system.
//
// -----------------------------------------------------------------------------
// BUSINESS CONTEXT
// -----------------------------------------------------------------------------
// A Data Model in UMH defines the structure of data that flows through the system.
// "Getting" a data model means retrieving all versions of an existing configuration
// entry by name, including the structure definitions as base64-encoded strings.
//
// The action retrieves a data model configuration with all its versions,
// providing access to the complete evolution history of the data model.
// -----------------------------------------------------------------------------

package actions

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/fsmv2/logger"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/config"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/constants"
	"github.com/united-manufacturing-hub/united-manufacturing-hub/umh-core/pkg/models"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// GetDataModelAction implements the Action interface for retrieving an existing Data Model.
// All fields are immutable after construction to avoid race conditions.
type GetDataModelAction struct {
	configManager config.ConfigManager

	outboundChannel chan *models.UMHMessage

	actionLogger *zap.SugaredLogger
	userEmail    string

	// Parsed request payload (only populated after Parse)
	payload models.GetDataModelPayload

	actionUUID   uuid.UUID
	instanceUUID uuid.UUID
}

// NewGetDataModelAction returns an un-parsed action instance.
func NewGetDataModelAction(userEmail string, actionUUID uuid.UUID, instanceUUID uuid.UUID, outboundChannel chan *models.UMHMessage, configManager config.ConfigManager) *GetDataModelAction {
	return &GetDataModelAction{
		userEmail:       userEmail,
		actionUUID:      actionUUID,
		instanceUUID:    instanceUUID,
		outboundChannel: outboundChannel,
		configManager:   configManager,
		actionLogger:    logger.For(logger.ComponentCommunicator).With("user", userEmail),
	}
}

// Parse implements the Action interface by extracting data model name from the payload.
func (a *GetDataModelAction) Parse(payload interface{}) error {
	// Parse the payload to get the data model name
	parsedPayload, err := ParseActionPayload[models.GetDataModelPayload](payload)
	if err != nil {
		return fmt.Errorf("failed to parse payload: %w", err)
	}

	a.payload = parsedPayload
	a.actionLogger.Debugf("Parsed GetDataModel action payload: name=%s", a.payload.Name)

	return nil
}

// Validate performs validation of the parsed payload.
func (a *GetDataModelAction) Validate() error {
	// Validate required fields
	if a.payload.Name == "" {
		return errors.New("missing required field Name")
	}

	return nil
}

// Execute implements the Action interface by retrieving the data model configuration.
func (a *GetDataModelAction) Execute() (interface{}, map[string]interface{}, error) {
	a.actionLogger.Info("Executing GetDataModel action")

	// Send confirmation that action is starting
	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionConfirmed,
		"Starting to retrieve data model: "+a.payload.Name, a.outboundChannel, models.GetDataModel)

	// Get configuration
	ctx, cancel := context.WithTimeout(context.Background(), constants.ActionTimeout)
	defer cancel()

	SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionExecuting,
		"Retrieving data model from configuration...", a.outboundChannel, models.GetDataModel)

	fullConfig, err := a.configManager.GetConfig(ctx, 0)
	if err != nil {
		errorMsg := fmt.Sprintf("Failed to get configuration: %v", err)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, a.outboundChannel, models.GetDataModel)

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	// Find the data model by name
	var foundDataModel *config.DataModelsConfig

	for _, dmc := range fullConfig.DataModels {
		if dmc.Name == a.payload.Name {
			foundDataModel = &dmc

			break
		}
	}

	if foundDataModel == nil {
		errorMsg := fmt.Sprintf("Data model with name %q not found", a.payload.Name)
		SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
			errorMsg, a.outboundChannel, models.GetDataModel)

		return nil, nil, fmt.Errorf("%s", errorMsg)
	}

	// Convert all versions to response format with base64-encoded structures
	responseVersions := make(map[string]models.GetDataModelVersion)
	for versionKey, versionData := range foundDataModel.Versions {
		// Convert config.Field to models.Field recursively
		modelsStructure := a.convertConfigFieldsToModelsFields(versionData.Structure, &fullConfig, make(map[string]bool))

		// Marshal the structure to YAML
		yamlData, err := yaml.Marshal(modelsStructure)
		if err != nil {
			errorMsg := fmt.Sprintf("Failed to marshal data model structure for version %s: %v", versionKey, err)
			SendActionReply(a.instanceUUID, a.userEmail, a.actionUUID, models.ActionFinishedWithFailure,
				errorMsg, a.outboundChannel, models.GetDataModel)

			return nil, nil, fmt.Errorf("%s", errorMsg)
		}

		// Base64 encode the YAML
		encodedStructure := base64.StdEncoding.EncodeToString(yamlData)

		responseVersions[versionKey] = models.GetDataModelVersion{
			EncodedStructure: encodedStructure,
			Structure:        modelsStructure,
		}
	}

	// Create response with all versions
	response := models.GetDataModelResponse{
		Name:        foundDataModel.Name,
		Description: foundDataModel.Description,
		Versions:    responseVersions,
	}

	return response, nil, nil
}

// convertConfigFieldsToModelsFields converts config.Field map to models.Field map recursively.
func (a *GetDataModelAction) convertConfigFieldsToModelsFields(configFields map[string]config.Field, fullConfig *config.FullConfig, visited map[string]bool) map[string]models.Field {
	modelsFields := make(map[string]models.Field)

	for key, configField := range configFields {
		var modelsModelRef *models.ModelRef
		if configField.ModelRef != nil {
			modelsModelRef = &models.ModelRef{
				Name:    configField.ModelRef.Name,
				Version: configField.ModelRef.Version,
			}
		}

		// Start with the base subfields
		var subfields map[string]models.Field
		if configField.Subfields != nil {
			subfields = a.convertConfigFieldsToModelsFields(configField.Subfields, fullConfig, visited)
		}

		// If getEnrichedTree is enabled, ModelRef exists, and we haven't visited this model yet
		if a.payload.GetEnrichedTree && modelsModelRef != nil && fullConfig != nil {
			refKey := modelsModelRef.Name + ":" + modelsModelRef.Version
			if !visited[refKey] {
				visited[refKey] = true

				// Find the referenced model in the full configuration
				for _, dataModel := range fullConfig.DataModels {
					if dataModel.Name == modelsModelRef.Name {
						if modelVersion, exists := dataModel.Versions[modelsModelRef.Version]; exists {
							// Recursively convert the referenced model's structure
							enrichedFields := a.convertConfigFieldsToModelsFields(modelVersion.Structure, fullConfig, visited)

							// Merge the enriched fields into the subfields
							if subfields == nil {
								subfields = make(map[string]models.Field)
							}

							for enrichedKey, enrichedField := range enrichedFields {
								subfields[enrichedKey] = enrichedField
							}
						}

						break
					}
				}

				delete(visited, refKey)
			}
		}

		modelsFields[key] = models.Field{
			PayloadShape: configField.PayloadShape,
			ModelRef:     modelsModelRef,
			Subfields:    subfields,
			Relational:   configRelationalToModels(configField.Relational),
		}
	}

	return modelsFields
}

// getUserEmail implements the Action interface by returning the user email associated with this action.
func (a *GetDataModelAction) getUserEmail() string {
	return a.userEmail
}

// getUuid implements the Action interface by returning the UUID of this action.
func (a *GetDataModelAction) getUuid() uuid.UUID {
	return a.actionUUID
}

// GetParsedPayload returns the parsed payload - exposed primarily for testing purposes.
func (a *GetDataModelAction) GetParsedPayload() models.GetDataModelPayload {
	return a.payload
}
